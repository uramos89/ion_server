// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package protocol defines the messages of the DSM coherence protocol of ION
// Server (Ivy with a fixed manager + ownership migration by locality;
// RF-02/RF-08/RF-11; specs US-011/US-070).
//
// Model: the anchor A(p)=p mod N is the fixed MANAGER of page p (it tracks the
// owner). The owner keeps the value and the copyset. Ownership MIGRATES to the accessor
// dominant one through a rebalancing operation governed by locality (not on
// every write), with an atomic handoff anchored at the manager.
//
// Data plane: it does not import the control plane (INV-1).
package protocol

import "encoding/binary"

// Kind is the DSM message type.
type Kind uint8

const (
	// Client -> manager (anchor):
	ReadReq   Kind = iota + 1 // requests a read copy (Shared)
	WriteReq                  // writes (write-invalidate)
	RMWAddReq                 // atomic read-modify-write (add)

	// Manager (anchor) -> owner:
	ShareReq   // the owner adds the requester to the copyset and returns the value
	OwnerWrite // the owner sets the value and invalidates its copyset
	OwnerRMW   // the owner applies += delta and invalidates its copyset
	RevokeReq  // the owner invalidates copyset+copy, releases ownership and returns the value
	GrantReq   // the new owner installs the value and takes ownership (Resp = InstallAck)

	// Owner -> sharer:
	Invalidate      // discards the Shared copy (transition -> Invalid)
	BatchInvalidate // batch of invalidations: pages encoded in Data as []int32 LE (US-016)

	// Page-byte DSM (bytedsm package): 4 KiB pages with write-invalidate.
	PageRead  // requests the full page (Resp carries Data)
	PageWrite // writes the full page to the home (Data)
	PageInval // invalidates the cached copy of a page (sharer)

	// Generic response (carries Value and/or Data when applicable).
	Resp
)

// Msg is a protocol message. One operation = one request + one Resp.
type Msg struct {
	Kind  Kind   `json:"k"`
	Page  int    `json:"p"`
	Value int64  `json:"v"`           // value read/written, delta in RMW, or result in Resp
	From  int    `json:"f"`           // id of the sending node / original requester
	Data  []byte `json:"d,omitempty"` // page contents (4 KiB) for PageRead/PageWrite (bytedsm)
}

// EncodePages serializes a list of page identifiers as int32 LE.
// Used by BatchInvalidate (US-016).
func EncodePages(pages []int) []byte {
	b := make([]byte, 4*len(pages))
	for i, p := range pages {
		binary.LittleEndian.PutUint32(b[4*i:], uint32(p))
	}
	return b
}

// DecodePages deserializes a list of page identifiers from int32 LE.
func DecodePages(b []byte) []int {
	pages := make([]int, len(b)/4)
	for i := range pages {
		pages[i] = int(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return pages
}
