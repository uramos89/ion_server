// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package protocol define los mensajes del protocolo de coherencia DSM de ION
// Server (Ivy con manager fijo + migración de propiedad por localidad;
// RF-02/RF-08/RF-11; specs US-011/US-070).
//
// Modelo: el ancla A(p)=p mod N es el MANAGER fijo de la página p (rastrea al
// dueño). El dueño guarda el valor y el copyset. La propiedad MIGRA al accesor
// dominante por una operación de rebalanceo gobernada por la localidad (no en
// cada escritura), con un handoff atómico anclado en el manager.
//
// Plano de datos: no importa el plano de control (INV-1).
package protocol

import "encoding/binary"

// Kind es el tipo de mensaje DSM.
type Kind uint8

const (
	// Cliente -> manager (ancla):
	ReadReq   Kind = iota + 1 // pide copia de lectura (Shared)
	WriteReq                  // escribe (write-invalidate)
	RMWAddReq                 // lectura-modificación-escritura atómica (suma)

	// Manager (ancla) -> dueño:
	ShareReq   // el dueño añade al solicitante al copyset y devuelve el valor
	OwnerWrite // el dueño fija el valor e invalida su copyset
	OwnerRMW   // el dueño aplica += delta e invalida su copyset
	RevokeReq  // el dueño invalida copyset+copia, suelta la propiedad y devuelve el valor
	GrantReq   // el nuevo dueño instala el valor y toma la propiedad (Resp = InstallAck)

	// Dueño -> sharer:
	Invalidate      // descarta la copia Shared (transición -> Invalid)
	BatchInvalidate // lote de invalidaciones: páginas codificadas en Data como []int32 LE (US-016)

	// DSM de páginas-byte (paquete bytedsm): páginas de 4 KiB con write-invalidate.
	PageRead  // pide la página completa (Resp lleva Data)
	PageWrite // escribe la página completa en el home (Data)
	PageInval // invalida la copia cacheada de una página (sharer)

	// Respuesta genérica (lleva Value y/o Data cuando aplica).
	Resp
)

// Msg es un mensaje del protocolo. Una operación = un request + un Resp.
type Msg struct {
	Kind  Kind   `json:"k"`
	Page  int    `json:"p"`
	Value int64  `json:"v"`           // valor leído/escrito, delta en RMW, o resultado en Resp
	From  int    `json:"f"`           // id del nodo emisor / solicitante original
	Data  []byte `json:"d,omitempty"` // contenido de página (4 KiB) para PageRead/PageWrite (bytedsm)
}

// EncodePages serializa una lista de identificadores de página como int32 LE.
// Usado por BatchInvalidate (US-016).
func EncodePages(pages []int) []byte {
	b := make([]byte, 4*len(pages))
	for i, p := range pages {
		binary.LittleEndian.PutUint32(b[4*i:], uint32(p))
	}
	return b
}

// DecodePages deserializa una lista de identificadores de página desde int32 LE.
func DecodePages(b []byte) []int {
	pages := make([]int, len(b)/4)
	for i := range pages {
		pages[i] = int(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return pages
}
