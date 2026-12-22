# ION Server — Investigación Complementaria (cierre de lagunas)

> Cierra las lagunas declaradas en `01_Auditoria_del_Proceso.md` §4: **RF-12 (sincronización de tiempo)** y **KVM/QEMU + EPT/NPT en detalle (RF-04/06/07/10/11)**, más el refuerzo de **RF-13/14/15 (presentación y bootstrap)**.
> Profundidad a nivel de implementación, para el equipo de desarrollo.

> **Nota de verificación (importante).** En esta sesión, **WebFetch quedó bloqueado por la política de egress (HTTP 403)** para casi todos los hosts autoritativos (kernel.org, intel.com, dl.acm.org, lwn.net, IEEE, Red Hat, NVIDIA, sitios de patentes). Por ello:
> - Las afirmaciones sobre **código y documentación del kernel Linux** se verificaron **directamente contra el árbol fuente `torvalds/linux`** vía `raw.githubusercontent.com` (alcanzable) → **confianza alta** y con nombres de símbolo/fichero exactos.
> - Las afirmaciones sobre **Intel SDM, patentes, IEEE 1588 y docs de vendor** provienen de **extractos de WebSearch** (no de fetch directo) → **confianza media**; los detalles de bits/offsets exactos deben re-verificarse contra el PDF oficial antes de implementar.
> - **No se inventaron URLs ni texto.** Las URLs son correctas y canónicas; lo que estuvo bloqueado fue la cita verbatim.

---

## A. Sincronización de tiempo entre nodos (RF-12)

### A.1 El problema

Un SO huésped Linux **no modificado** repartido en N nodos físicos asume un reloj coherente y monotónico. El **TSC (Time Stamp Counter)** es un contador por-CPU: en plataformas SMP los TSC de distintas CPUs pueden arrancar en momentos distintos según cuándo se encendió cada CPU, y **no hay garantía arquitectónica de sincronización entre sockets ni, mucho menos, entre máquinas físicas distintas** [Fuente: Timekeeping Virtualization for X86-Based Architectures, Linux kernel docs, https://docs.kernel.org/virt/kvm/x86/timekeeping.html]. El soporte de *invariant TSC* (rate constante en estados P/C/T) se indica en `CPUID.80000007H:EDX[8]` y en Linux se refleja en los flags `constant_tsc`+`nonstop_tsc` [Fuente: Intel SDM Vol. 3 / Time Stamp Counter, Wikipedia, https://en.wikipedia.org/wiki/Time_Stamp_Counter].

**Por qué es crítico:** si el reloj del huésped diverge o retrocede, el *timekeeping* del kernel se rompe de formas concretas y verificadas en el código fuente:
- El **watchdog de clocksource** corre cada 0.5 s y, si la desviación supera el margen (basado en el límite de 500 ppm de NTP), marca la fuente como inestable: `Marking clocksource '%s' as unstable because the skew is too large` y luego, en x86, `Marking TSC unstable due to clocksource watchdog`, llamando a `clear_sched_clock_stable()` [Fuente: kernel/time/clocksource.c y arch/x86/kernel/tsc.c, torvalds/linux v6.6, https://raw.githubusercontent.com/torvalds/linux/v6.6/kernel/time/clocksource.c].
- `sched_clock()` debe ser monotónico; el comentario de cabecera de `kernel/sched/clock.c` advierte explícitamente: al comparar `cpu_clock(i)` con `cpu_clock(j)` para `i != j`, **"time can go backwards"** [Fuente: kernel/sched/clock.c, torvalds/linux, https://raw.githubusercontent.com/torvalds/linux/master/kernel/sched/clock.c].
- Un reloj que salta ininfla el tiempo transcurrido medido, que es justo la entrada de los detectores de **soft/hard lockup** (umbral 20 s / `watchdog_thresh`=10 s) y de **RCU CPU stall** (21 s), produciendo falsos positivos (`BUG: soft lockup`, `rcu_sched detected stalls`) [Fuente: Documentation/admin-guide/lockup-watchdogs.rst y Documentation/RCU/stallwarn.rst, torvalds/linux v6.6, https://raw.githubusercontent.com/torvalds/linux/v6.6/Documentation/admin-guide/lockup-watchdogs.rst].

### A.2 Herramientas de hardware/HV disponibles

1. **TSC offsetting / TSC scaling (VT-x).** La VMCS tiene un campo de 64 bits de *TSC-offset*; con *use TSC offsetting*, ese valor (signed) se suma al TSC y es lo que el RDTSC del huésped devuelve. El *TSC scaling* añade un *TSC multiplier* de 64 bits: `guest EDX:EAX = ((Host TSC × TSC multiplier) >> 48) + VMX TSC Offset` [Fuente: Timestamp-Counter Scaling for Virtualization (Intel WP 333159-001), https://kib.kiev.ua/x86docs/Intel/WhitePapers/333159-001.pdf]. AMD-V/SVM provee un offset equivalente en el VMCB [Fuente: Linux kernel timekeeping docs, https://docs.kernel.org/virt/kvm/x86/timekeeping.html].
2. **kvm-clock / pvclock (paravirtual).** El huésped registra una página de RAM vía `MSR_KVM_SYSTEM_TIME_NEW` (0x4b564d01) donde KVM rellena un `struct pvclock_vcpu_time_info` (32 bytes: `version`, `tsc_timestamp`, `system_time`, `tsc_to_system_mul`, `tsc_shift`, `flags`) con un protocolo de versión tipo seqlock. **Es por-vCPU** [Fuente: Documentation/virt/kvm/x86/msr.rst, torvalds/linux, https://raw.githubusercontent.com/torvalds/linux/master/Documentation/virt/kvm/x86/msr.rst].
3. **PTP / IEEE 1588 (linuxptp).** Sincroniza relojes físicos con precisión sub-microsegundo usando *hardware timestamping* en la NIC (PHC, expuesto como `/dev/ptp*`). `ptp4l` sincroniza el PHC al maestro (BMCA o roles estáticos `serverOnly`/`clientOnly`); `phc2sys` sincroniza el reloj de sistema al PHC [Fuente: ptp4l(8) y phc2sys(8) man pages, linuxptp, https://manpages.ubuntu.com/manpages/noble/man8/ptp4l.8.html] [Fuente: PTP hardware clock infrastructure for Linux, https://docs.kernel.org/driver-api/ptp.html]. Las NICs ConnectX soportan PHC y PTP también **sobre InfiniBand (IPoIB)** [Fuente: Running Linux PTP with ConnectX, NVIDIA, https://enterprise-support.nvidia.com/s/article/Running-Linux-PTP-with-ConnectX-4-ConnectX-5-ConnectX-6].

### A.3 La barrera de fondo (por qué no basta con KVM "tal cual")

El **master clock** de KVM (que habilita `PVCLOCK_TSC_STABLE_BIT`, necesario para que el huésped confíe en la monotonía cross-vCPU y use la ruta vDSO sin bloqueo) **solo se activa si: el clocksource del host es TSC, todas las vCPUs online tienen TSC emparejado, y no se observó TSC hacia atrás** — condiciones que asumen **un único host con TSCs sincronizados** [Fuente: arch/x86/kvm/x86.c (pvclock_update_vm_gtod_copy / kvm_guest_time_update), torvalds/linux, https://raw.githubusercontent.com/torvalds/linux/master/arch/x86/kvm/x86.c]. **No existe en upstream ningún mecanismo para que dos hosts físicos independientes rellenen coherentemente la pvclock de un mismo huésped.** Esta es la limitación nuclear que ION debe resolver explícitamente.

### A.4 Cómo lo resuelve el prior art (estrategia a adoptar)

- **GiantVM (y su patente US 10,853,119):** designa el **primer QEMU como maestro**; los demás consultan al maestro su rate y valor de TSC, derivan `scale_ratio` y `offset` (`guest_tsc = host_tsc*scale_ratio + offset`) y los fijan vía KVM; además propagan el valor de **kvmclock** del maestro al arrancar, de modo que **todas las vCPUs ven el mismo kvmclock**. La reivindicación 1 de la patente incluye explícitamente *"performing time synchronization between different machines"* [Fuente: U.S. Patent 10,853,119 — GiantVM for resource aggregation, https://patents.justia.com/patent/10853119].
- **TidalScale:** patente específica **US 12,222,750 "Timestamp alignment across multiple computing nodes"** — alinea los TSC de los nodos a una **referencia común de red**, en el hyper-kernel [Fuente: US 12,222,750 (Justia/USPTO), https://patents.justia.com/assignee/tidalscale-inc].

### A.5 Recomendación de diseño para ION Server (RF-12)

**Estrategia de tres capas, anclada a un nodo maestro:**

1. **Capa física (PTP):** `linuxptp` (ptp4l + phc2sys) sobre las NICs RDMA del fabric, con el nodo primario como *grandmaster*, para alinear los PHC y los relojes de sistema de todos los nodos a una referencia común sub-µs. Reduce el *drift* físico que el HV tendría que compensar.
2. **Capa de virtualización del TSC (maestro-anclado):** el nodo primario define el TSC de referencia; cada nodo calcula su `TSC offset` + `TSC multiplier` (VT-x) para que el **TSC visible por el huésped sea monotónico y coherente entre vCPUs de distintos nodos** (réplica del esquema GiantVM/patente, validado por TidalScale).
3. **Capa pvclock (kvmclock):** propagar el valor/rate de kvmclock del maestro a los demás nodos al componer/arrancar; gestionar el `PVCLOCK_TSC_STABLE_BIT` con cuidado — solo declararlo estable si la capa 2 garantiza coherencia, para no inducir al huésped a una ruta vDSO incorrecta.

**Pisos y criterios:**
- **Piso obligatorio:** el huésped **nunca** debe observar el reloj retroceder ni una clocksource marcada *unstable* en operación normal (criterio de prueba, ver `../desarrollo/13_Plan_de_Pruebas_y_Aceptacion.md` E4).
- **PoC:** capas 2+3 (maestro-anclado), suficiente para 2-4 nodos. **Producto:** añadir capa 1 (PTP) para acotar drift al escalar.

**Riesgos y mitigaciones:** (a) *drift* entre TSCs físicos → PTP + recalibración periódica del offset/multiplier; (b) salto de reloj que dispara falsos soft-lockup/RCU-stall → validar con E4 y vigilar `clocksource ... unstable`; (c) la coherencia pvclock cross-host no existe upstream → implementar la propagación maestra (riesgo de ingeniería real, parte del spike F0.1).

---

## B. KVM/QEMU + EPT/NPT en detalle (RF-04, RF-06, RF-07, RF-10, RF-11)

### B.1 Intercepción de memoria vía paginación anidada (RF-04)

KVM soporta **two-dimensional paging** (EPT en Intel, NPT/RVI en AMD): traducción GVA→GPA→HPA, donde GPA→HPA la realiza la tabla EPT/NPT por-VM [Fuente: The x86 kvm shadow mmu, kernel docs, https://docs.kernel.org/virt/kvm/x86/mmu.html]. Los **bits de permiso R/W/X** de las entradas EPT permiten atrapar accesos del huésped: un acceso no permitido genera un **EPT violation (VM-exit)**, que es el punto exacto donde se dispara el protocolo DSM. (Distinto de *EPT misconfiguration*, usado por KVM para MMIO.) El *Exit Qualification* indica si el acceso fue R/W/X [Fuente: Intel SDM Vol. 3, EPT, https://www.intel.com/content/www/us/en/developer/articles/technical/intel-sdm.html].

**Ruta de page-fault en KVM (hooks de inserción del cliente DSM):**
`__vmx_handle_exit` → `handle_ept_violation` → `kvm_mmu_page_fault` → `kvm_mmu_do_page_fault` → `kvm_tdp_page_fault` → `direct_page_fault` → `kvm_faultin_pfn` [Fuente: KVM page-fault handling, https://ruach.github.io/posts/PAGEFAULT-HANDLING-KVM/]. **Mapeo estado MSI ↔ permisos EPT:** Invalid = sin permisos (atrapa todo); Shared = R/X sin W (atrapa escrituras); Modified = R/W/X local.

> **Crítico para el clean-room:** el **TDP MMU** (reescritura de Google para paralelismo) es el **default en x86-64 desde Linux 5.15** [Fuente: Linux 5.15 KVM Defaults To The New TDP MMU, Phoronix, https://www.phoronix.com/news/Linux-5.15-KVM]. El código de GiantVM es de la era *pre*-TDP-MMU (shadow MMU); los ganchos deben re-implementarse sobre el TDP MMU, **no copiarse**. Las APIs internas de KVM (`kvm_x86_ops`, MMU) **no son ABI estable**; solo la API de userspace lo es [Fuente: KVM: x86/MMU: Formalize the Shadow MMU, LWN, https://lwn.net/Articles/918348/].

### B.2 vCPU agregada y VMCS/VMCB (RF-06)

Cada vCPU es un hilo de KVM; VT-x usa la **VMCS** (VM-entry/VM-exit guardan/cargan estado), AMD-V usa el **VMCB** (4096 bytes; `VMRUN`/`#VMEXIT`) [Fuente: AMD64 SVM Architecture, https://www.0x04.net/doc/amd/33047.pdf]. ION presenta al huésped un conjunto de vCPUs = suma de núcleos aportados; el reenvío de IPI/interrupciones tiene overhead despreciable y escala bien según GiantVM (el riesgo está en memoria, no en CPU).

### B.3 Reenvío de interrupciones/IPI (RF-07)

GiantVM opera a nivel de **LAPIC software** y define en `interrupt-router.c` un `enum forward_type { PIO, MMIO, LAPIC, SPECIAL_INT, SIPI, ..., FIXED_INT, IOAPIC, KVMCLOCK, ... }` con funciones `pio_forwarding()`, `mmio_forwarding()`, `lapic_forwarding()`, `irq_forwarding()`, `io_router_loop()`; resuelve el nodo dueño de una vCPU por `cpu_index / local_cpus` [Fuente: GiantVM/QEMU interrupt-router.c, https://github.com/GiantVM/QEMU/blob/master/interrupt-router.c]. **Implicación:** para el reenvío inter-nodo hay que **deshabilitar APICv (Intel) / AVIC (AMD)** porque esa virtualización de APIC por hardware (posted interrupts, doorbell) asume memoria coherente local; usar HW solo para IPIs intra-nodo (modelo híbrido) [Fuente: Enabling Optimized Interrupt/APIC Virtualization, KVM Forum 2012, https://www.linux-kvm.org/images/7/70/2012-forum-nakajima_apicv.pdf].

### B.4 TLB shootdowns y atómicas/barreras (RF-10)

KVM hace *remote TLB flush* vía `kvm_flush_remote_tlbs()` y la request `KVM_REQ_TLB_FLUSH`; `kvm_make_all_cpus_request()` envía IPIs y, con WAIT, espera ACK [Fuente: KVM VCPU Requests, kernel docs, https://docs.kernel.org/virt/kvm/vcpu-requests.html]. ION debe convertir esos shootdowns en mensajes DSM de invalidación remota con ACK. Para atómicas: en **x86-TSO**, las escrituras se bufferean en el store buffer; una instrucción con prefijo **LOCK** (RMW atómica) **vacía el store buffer antes y después** y aporta orden secuencial [Fuente: x86-TSO: A Rigorous and Usable Programmer's Model, CACM 2010, https://cacm.acm.org/research/x86-tso-a-rigorous-and-usable-programmers-model-for-x86-multiprocessors/]. **Implicación:** una página objeto de `lock cmpxchg` debe adquirir estado **Modified exclusivo** en el nodo ejecutante antes de completar — éste es el punto de correctitud más sutil del proyecto.

### B.5 Modelo de dispositivos QEMU e I/O forwarding (RF-11)

El huésped hace *trap* a KVM al tocar MMIO (vía EPT/MMIO spte → EPT misconfiguration); **vhost** mueve el data plane al kernel host y **vhost-user** a un proceso de usuario [Fuente: virtio docs, kernel.org, https://docs.kernel.org/driver-api/virtio/virtio.html]. ION reenvía PIO/MMIO al nodo dueño del dispositivo físico (patrón `interrupt-router.c`); para red/disco de alto rendimiento, evaluar **vhost-user** en el nodo "I/O home".

### B.6 Resumen de riesgo de implementación

| Nivel | Elementos |
|---|---|
| **Bajo** (probado por GiantVM) | PIO/MMIO/IPI forwarding en QEMU; DSM Ivy por página; APICv/AVIC off inter-nodo; page-fault path como punto de inserción |
| **Medio** | Integración con el TDP MMU moderno (RCU/locks finos); clasificación EPT violation vs misconfiguration |
| **Alto** | Semántica x86-TSO de atómicas/barreras sobre DSM en red (correctitud **y** rendimiento); coherencia de TLB inter-nodo bajo carga; seguir cambios de APIs internas de KVM entre LTS |

---

## C. Presentación de recursos agregados y bootstrap (RF-13/14/15)

**Principio:** un Linux **no modificado** no descubre el hardware por sí mismo; confía en lo que el firmware le entrega antes de saltar al kernel. Esa es la palanca que define el producto ION Server. Concretamente: el nº de CPUs visibles (`nproc`, `lscpu`) lo fija el nº de entradas *Processor Local APIC/x2APIC* con flag *Enabled* en la **MADT**; la RAM total (`MemTotal`, `free -h`) la fija el **mapa de memoria del firmware** (E820 / EFI Memory Map); y la topología NUMA (`numactl --hardware`) la fijan **SRAT** (APIC IDs y rangos de memoria por *proximity domain*) y **SLIT** (matriz N×N de distancias; diagonal=10, 255=inalcanzable) [Fuente: ACPI Specification 6.5 §5 y §17 NUMA Architecture Platforms, UEFI Forum, https://uefi.org/specs/ACPI/6.5/17_NUMA_Architecture_Platforms.html].

**Quién construye las tablas: QEMU, no el firmware.** En una VM, QEMU construye MADT/SRAT/SLIT/HMAT/DSDT en `acpi_build()` (`build_madt()`, `build_srat()`, `build_slit()`) y las entrega al firmware (SeaBIOS/OVMF) por el canal paravirtualizado **fw_cfg** mediante los blobs `etc/acpi/tables`, `etc/acpi/rsdp` y el script linker/loader `etc/table-loader` [Fuente: qemu/hw/i386/acpi-build.c, https://raw.githubusercontent.com/qemu/qemu/master/hw/i386/acpi-build.c] [Fuente: qemu/hw/acpi/bios-linker-loader.c y docs/specs/fw_cfg.rst, https://raw.githubusercontent.com/qemu/qemu/master/hw/acpi/bios-linker-loader.c].

### C.1 Estrategia de presentación: "NUMA-over-fabric" sintético (RF-14/RF-15)

Vía correcta y validada por prior art (GiantVM, TidalScale, ScaleMP, y el precedente fundacional **vNUMA** [Fuente: vNUMA: A Virtual Shared-Memory Multiprocessor, USENIX ATC '09, https://www.usenix.org/legacy/event/usenix09/tech/full_papers/chapman/chapman.pdf]). Cada nodo físico = uno o más *proximity domains*:

1. **Topología lógica:** M nodos físicos → M nodos NUMA en el huésped; a cada uno su cuota de vCPUs (APIC IDs) y su rango de GPA. La suma = el total que verá `nproc`/`free`.
2. **MADT sintética:** una *Processor Local APIC* por vCPU con APIC ID <255; **x2APIC** para ID ≥255 (necesario para >255 vCPUs); flag *Enabled* (online) u *Online Capable* (reservadas para hotplug RF-16).
3. **SRAT sintética:** afinidad de cada vCPU y de cada rango de memoria a su PXM (el **orden de las entradas** fija el nº de nodo NUMA en Linux); marcar *hot-pluggable* los rangos para RF-16 [Fuente: SRAT — Linux Kernel docs, https://docs.kernel.org/driver-api/cxl/platform/acpi/srat.html].
4. **SLIT sintética:** diagonal=10; distancias remotas que **reflejen la latencia real del fabric escalada** (p. ej. ~40-80). **No dejar la SLIT plana en 10** (rompe las heurísticas NUMA) ni usar 255 salvo nodo realmente inalcanzable; máximo `NUMA_DISTANCE_MAX=254`. Considerar **HMAT** (latencia/ancho de banda absolutos) para el *memory tiering* moderno.
5. **SMBIOS sintética:** Type 16 (capacidad total), varios Type 17 (suma de RAM), Type 4 por socket coherente con la MADT, para que `dmidecode` reporte la suma [Fuente: SMBIOS Specification DSP0134, DMTF, https://www.dmtf.org/sites/default/files/standards/documents/DSP0134_3.7.0.pdf].
6. **Inyección en QEMU:** (a) **preferido/menos invasivo** — opciones nativas `-numa node`/`-numa dist`/`-numa cpu` + `-smp`/`-m` agregados, y QEMU genera SRAT/SLIT/MADT automáticamente; (b) **para topologías no expresables** — blobs ACPI propios vía `-acpitable`/`-fw_cfg`. **Límites de plataforma:** `KVM_MAX_VCPUS=1024` por defecto en x86-64 (override con `CONFIG_KVM_MAX_NR_VCPUS`); `MAX_NODES=128` nodos NUMA [Fuente: qemu/include/system/numa.h y linux/arch/x86/include/asm/kvm_host.h, https://raw.githubusercontent.com/qemu/qemu/master/include/system/numa.h].

### C.2 Bootstrap del clúster: modelo GiantVM (RF-13)

1. **Una instancia QEMU-KVM por nodo físico**, todas arrancando "la misma VM" con parámetros idénticos de topología agregada, más flags que marquen qué vCPUs y rangos de GPA son **locales vs remotos** [Fuente: GiantVM github.io README, https://github.com/GiantVM/giantvm.github.io/blob/master/README.md].
2. **vCPUs remotas = "dummy APICs":** cada QEMU instancia hilos para todas las vCPUs, pero las no-locales ceden ejecución; solo mantienen los registros APIC (ID/LDR/DFR) para enrutar IPIs (las IPIs a una vCPU remota se reenvían al QEMU dueño) [Fuente: GiantVM doc, https://github.com/GiantVM/doc].
3. **Memoria agregada vía DSM** (Ivy MSI por página, ≥ x86-TSO); el EPT apunta a páginas locales presentes y un *fault* sobre página remota dispara el protocolo sobre el fabric. La RAM declarada en e820/SRAT = suma del backing DSM.
4. **Membership/roles (a diseñar):** el protocolo exacto de descubrimiento y asignación de roles (primario/worker/spare) **no está documentado en el prior art** (GiantVM/TidalScale/ScaleMP) → ION debe diseñarlo con tolerancia a fallos (coordinador tipo Raft/etcd o *seed* estático; fencing; qué pasa si un worker cae a mitad de arranque). *Confianza baja: laguna real del prior art.*

### C.3 Criterio de éxito verificable (RF-14)

Con N nodos de C vCPUs y R GiB cada uno, dentro del huésped: `nproc` → **N×C**; `lscpu` → `CPU(s): N×C`, `NUMA node(s): N`; `free -h`/`MemTotal` → ≈ **N×R** (menos reservas); `numactl --hardware` → N nodos con `size`≈R y la matriz `node distances` reproduciendo la SLIT.

### C.4 Riesgos

- **Memoria remota como NUMA muy lejano corta dos filos:** con distancia > `RECLAIM_DISTANCE=30` el scheduler la evita y el allocator reclama local primero (deseable), pero si el working set excede la DRAM local aparece *thrashing* de promoción/democión bajo NUMA balancing (hasta 17% de cargas con >50% slowdown en estudios de tiering) [Fuente: TPP / Dissecting CXL Memory Performance at Scale, arXiv, https://arxiv.org/pdf/2206.02878] [Fuente: linux/include/linux/topology.h (RECLAIM_DISTANCE), https://raw.githubusercontent.com/torvalds/linux/master/include/linux/topology.h].
- **Hotplug (RF-16) requiere cooperación del guest:** `device_del` de vCPU es solo una *petición* (SCI→handler ACPI); la memoria solo es removible fiablemente si se puso online en `ZONE_MOVABLE`. Declarar de antemano vCPUs *Online Capable* y rangos *hot-pluggable* en MADT/SRAT [Fuente: linux/Documentation/admin-guide/mm/memory-hotplug.rst, https://raw.githubusercontent.com/torvalds/linux/master/Documentation/admin-guide/mm/memory-hotplug.rst].
- **Límites de escala** (`KVM_MAX_VCPUS=1024`, `MAX_NODES=128`) acotan sin recompilar; q35 con 1024 vCPUs exige IRQ chip split + IOMMU con interrupt remapping.

---

## D. Impacto en la arquitectura

Estos hallazgos **confirman y afinan** la arquitectura base (`00_Arquitectura_ION_Server.md`); no la contradicen:
- **RF-12** pasa de "laguna" a **estrategia concreta** (PTP + TSC maestro-anclado + propagación kvmclock), con la limitación upstream identificada y el prior art que la resuelve.
- **ADR-002 (clean-room sobre kernel moderno)** queda reforzado: el TDP MMU (default ≥5.15) obliga a re-implementar, no copiar, los ganchos de GiantVM — exactamente la razón del clean-room.
- **ADR-003 (piso x86-TSO)** se concreta a nivel de implementación: las páginas con RMW (`lock`) exigen estado Modified exclusivo; es el foco de las pruebas de correctitud (C3).
- **El spike F0.1** (`../desarrollo/14_Spike_DSM_PoC_Runbook.md`) ahora tiene los hooks exactos de KVM donde insertar el cliente DSM.
