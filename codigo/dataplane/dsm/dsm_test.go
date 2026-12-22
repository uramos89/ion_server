// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package dsm

import (
	"sync"
	"testing"
)

// C3 (núcleo) sobre RED REAL: N nodos haciendo RMW atómicas concurrentes sobre la
// misma página (vía TCP, con el detector de carreras en CI) no pierden updates.
func TestNetworkedNoLostUpdates(t *testing.T) {
	const n, perNode = 4, 300
	nodes, err := NewCluster(n)
	if err != nil {
		t.Fatal(err)
	}
	defer CloseCluster(nodes)

	var wg sync.WaitGroup
	for _, nd := range nodes {
		wg.Add(1)
		go func(nd *Node) {
			defer wg.Done()
			for i := 0; i < perNode; i++ {
				if _, err := nd.RMWAdd(0, 1); err != nil {
					t.Errorf("RMWAdd: %v", err)
					return
				}
			}
		}(nd)
	}
	wg.Wait()

	got, err := nodes[0].Read(0) // el home tiene el valor autoritativo
	if err != nil {
		t.Fatal(err)
	}
	if want := int64(n * perNode); got != want {
		t.Fatalf("RMW distribuido perdió actualizaciones: got=%d want=%d", got, want)
	}
}

// Write-invalidate sobre red: una escritura invalida la copia cacheada del lector,
// que en su siguiente lectura ve el valor nuevo (no uno obsoleto).
func TestNetworkedWriteInvalidates(t *testing.T) {
	nodes, err := NewCluster(2)
	if err != nil {
		t.Fatal(err)
	}
	defer CloseCluster(nodes)

	if err := nodes[0].Write(0, 42); err != nil { // page 0 home = node 0
		t.Fatal(err)
	}
	if v, _ := nodes[1].Read(0); v != 42 { // node1 cachea 42
		t.Fatalf("lectura inicial: got=%d want=42", v)
	}
	if err := nodes[0].Write(0, 43); err != nil { // invalida la caché de node1
		t.Fatal(err)
	}
	if v, _ := nodes[1].Read(0); v != 43 {
		t.Fatalf("lectura tras invalidación: got=%d want=43 (copia obsoleta no invalidada)", v)
	}
}

// La localidad se contabiliza: home propio y aciertos de caché son locales; el
// primer acceso a una página remota cruza la red.
func TestNetworkedLocality(t *testing.T) {
	nodes, err := NewCluster(2)
	if err != nil {
		t.Fatal(err)
	}
	defer CloseCluster(nodes)

	if _, err := nodes[0].Read(0); err != nil { // home local
		t.Fatal(err)
	}
	if _, err := nodes[1].Read(0); err != nil { // remoto (primera vez)
		t.Fatal(err)
	}
	if _, err := nodes[1].Read(0); err != nil { // local (caché)
		t.Fatal(err)
	}
	if m := nodes[1].Metrics(); m.Remote != 1 || m.Local != 1 {
		t.Fatalf("localidad node1: local=%d remote=%d (want 1/1)", m.Local, m.Remote)
	}
	if m := nodes[0].Metrics(); m.Local != 1 || m.Remote != 0 {
		t.Fatalf("localidad node0: local=%d remote=%d (want 1/0)", m.Local, m.Remote)
	}
}

func TestHomeOf(t *testing.T) {
	for _, c := range []struct{ page, n, want int }{{0, 4, 0}, {5, 4, 1}, {7, 3, 1}} {
		if got := homeOf(c.page, c.n); got != c.want {
			t.Fatalf("homeOf(%d,%d)=%d want %d", c.page, c.n, got, c.want)
		}
	}
}

// El MISMO protocolo de coherencia sobre el transporte en memoria (pluggable, sin
// sockets): sin pérdida de actualizaciones bajo concurrencia real (-race en CI).
func TestMemClusterNoLostUpdates(t *testing.T) {
	const n, perNode = 4, 500
	nodes := NewMemCluster(n)
	defer CloseCluster(nodes)

	var wg sync.WaitGroup
	for _, nd := range nodes {
		wg.Add(1)
		go func(nd *Node) {
			defer wg.Done()
			for i := 0; i < perNode; i++ {
				if _, err := nd.RMWAdd(0, 1); err != nil {
					t.Errorf("RMWAdd: %v", err)
					return
				}
			}
		}(nd)
	}
	wg.Wait()

	got, err := nodes[0].Read(0)
	if err != nil {
		t.Fatal(err)
	}
	if want := int64(n * perNode); got != want {
		t.Fatalf("Mem: RMW distribuido perdió actualizaciones: got=%d want=%d", got, want)
	}
}

// El home detecta false sharing cuando varios nodos escriben la misma página en
// ping-pong (RF-05); el contador FalseSharing del home sube.
func TestNetworkedDetectsFalseSharing(t *testing.T) {
	nodes := NewMemCluster(3)
	defer CloseCluster(nodes)
	// page 0 home = node 0; nodes 1 y 2 alternan escrituras -> ping-pong.
	for r := 0; r < 8; r++ {
		if err := nodes[1].Write(0, int64(r)); err != nil {
			t.Fatal(err)
		}
		if err := nodes[2].Write(0, int64(r)); err != nil {
			t.Fatal(err)
		}
	}
	if fs := nodes[0].Metrics().FalseSharing; fs == 0 {
		t.Fatal("el home debió detectar false sharing (ping-pong de escritores)")
	}
	// La página propia de node 1, escrita solo por él, NO debe marcarse.
	for i := 0; i < 10; i++ {
		if err := nodes[1].Write(1, int64(i)); err != nil {
			t.Fatal(err)
		}
	}
	if fs := nodes[1].Metrics().FalseSharing; fs != 0 {
		t.Fatalf("escritura estable de un solo nodo no debió marcarse: FalseSharing=%d", fs)
	}
}

// El home recomienda migrar (LaS) una página dominada por un accesor remoto
// (RF-08/09, ADR-006).
func TestNetworkedLocalityAdvice(t *testing.T) {
	nodes := NewMemCluster(2)
	defer CloseCluster(nodes)
	// page 0 home = node 0; solo node 1 la accede (escribe) -> home aconseja 0->1.
	for i := 0; i < 20; i++ {
		if err := nodes[1].Write(0, int64(i)); err != nil {
			t.Fatal(err)
		}
	}
	adv := nodes[0].LocalityAdvice()
	found := false
	for _, mv := range adv {
		if mv.Page == 0 && mv.From == 0 && mv.To == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("el home debió recomendar migrar page0 0->1; advice=%+v", adv)
	}
}

// Tras el rebalanceo, la propiedad migra al accesor dominante: sus accesos pasan a
// ser LOCALES (ganancia de localidad) sin perder coherencia (RF-08/09).
func TestMigrationMakesAccessLocal(t *testing.T) {
	nodes := NewMemCluster(2)
	defer CloseCluster(nodes)

	for i := 1; i <= 20; i++ { // node1 domina page0 (home = node0)
		if err := nodes[1].Write(0, int64(i)); err != nil {
			t.Fatal(err)
		}
	}
	if migr := nodes[0].RebalanceLocality(); migr == 0 {
		t.Fatal("el ancla debió migrar page0 a node1")
	}
	if m := nodes[0].Metrics(); m.Migrations != 1 {
		t.Fatalf("Migrations: got=%d want=1", m.Migrations)
	}

	before := nodes[1].Metrics()
	v, err := nodes[1].Read(0) // nuevo dueño: acceso LOCAL
	if err != nil {
		t.Fatal(err)
	}
	after := nodes[1].Metrics()
	if v != 20 {
		t.Fatalf("valor tras migración: got=%d want=20", v)
	}
	if after.Local != before.Local+1 || after.Remote != before.Remote {
		t.Fatalf("el acceso del nuevo dueño debió ser LOCAL: local %d->%d remote %d->%d",
			before.Local, after.Local, before.Remote, after.Remote)
	}
	// El ancla (ya solo manager) reenvía y ve el valor coherente.
	if v0, _ := nodes[0].Read(0); v0 != 20 {
		t.Fatalf("lectura vía ancla tras migración: got=%d want=20", v0)
	}
}

// La coherencia se mantiene tras migrar: RMW concurrentes cross-nodo sobre una
// página migrada no pierden actualizaciones.
func TestMigrationThenConcurrentRMW(t *testing.T) {
	const n, perNode = 3, 200
	nodes := NewMemCluster(n)
	defer CloseCluster(nodes)

	for i := 0; i < 20; i++ { // node1 domina page0 -> migrará a node1
		_, _ = nodes[1].RMWAdd(0, 1)
	}
	nodes[0].RebalanceLocality() // page0 -> node1

	base, _ := nodes[1].Read(0)
	var wg sync.WaitGroup
	for _, nd := range nodes {
		wg.Add(1)
		go func(nd *Node) {
			defer wg.Done()
			for i := 0; i < perNode; i++ {
				if _, err := nd.RMWAdd(0, 1); err != nil {
					t.Errorf("RMWAdd: %v", err)
					return
				}
			}
		}(nd)
	}
	wg.Wait()

	got, _ := nodes[1].Read(0) // node1 es dueño
	if want := base + int64(n*perNode); got != want {
		t.Fatalf("RMW concurrente sobre página migrada perdió updates: got=%d want=%d", got, want)
	}
}

// El gobernador NO migra una página en contención (false-sharing), aunque un nodo
// domine los accesos: degradar a home-based evita el ping-pong de propiedad
// (pre-mortem clase 9 / Regla 11).
func TestGovernorSkipsThrashingPage(t *testing.T) {
	nodes := NewMemCluster(3)
	defer CloseCluster(nodes)

	// page0 (home = node0): node1 domina (2 de cada 3 escrituras) PERO con
	// alternancia node1/node2 -> el detector la marca como thrashing.
	for r := 0; r < 7; r++ {
		_ = nodes[1].Write(0, int64(r))
		_ = nodes[1].Write(0, int64(r))
		_ = nodes[2].Write(0, int64(r))
	}

	migr := nodes[0].RebalanceLocality()
	m := nodes[0].Metrics()
	if migr != 0 || m.Migrations != 0 {
		t.Fatalf("no debió migrar una página en contención: migr=%d Migrations=%d", migr, m.Migrations)
	}
	if m.MigrationsSkipped == 0 {
		t.Fatal("el gobernador debió contabilizar la migración evitada (thrashing)")
	}
}
