// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package vhostuser implements a vhost-user backend (US-062, RF-11) that
// connects the guest's virtual NIC (virtio-net) to a TAP device on the owner
// node. QEMU starts as the frontend and connects to the backend's Unix socket.
//
// Protocol: vhost-user spec 1.4 (https://qemu-project.gitlab.io/qemu/interop/vhost-user.html)
// Supported messages: feature negotiation, memory, vring setup, RX/TX data.
package vhostuser

// ─── vhost-user message types ─────────────────────────────────────────────

const (
	MsgGetFeatures        = 1
	MsgSetFeatures        = 2
	MsgSetOwner           = 3
	MsgResetOwner         = 4
	MsgSetMemTable        = 5
	MsgSetLogBase         = 6
	MsgSetLogFD           = 7
	MsgSetVringNum        = 8
	MsgSetVringAddr       = 9
	MsgSetVringBase       = 10
	MsgGetVringBase       = 11
	MsgSetVringKick       = 12
	MsgSetVringCall       = 13
	MsgSetVringErr        = 14
	MsgGetProtocolFeatures = 15
	MsgSetProtocolFeatures = 16
	MsgGetQueueNum        = 17
	MsgSetVringEnable     = 18
)

// Header flags (bits 0-1 = version = 1, bit 2 = reply, bit 3 = need_reply).
const (
	FlagVersion   uint32 = 0x1
	FlagReply     uint32 = 0x4
	FlagNeedReply uint32 = 0x8
)

// virtio features (bit positions in the u64 features word).
const (
	FeatureNetChecksum     uint64 = 1 << 0
	FeatureNetGuestTSO4    uint64 = 1 << 7
	FeatureNetGuestTSO6    uint64 = 1 << 8
	FeatureNetGuestECN     uint64 = 1 << 9
	FeatureNetGuestUFO     uint64 = 1 << 10
	FeatureNetHostTSO4     uint64 = 1 << 11
	FeatureNetHostTSO6     uint64 = 1 << 12
	FeatureNetHostECN      uint64 = 1 << 13
	FeatureNetHostUFO      uint64 = 1 << 14
	FeatureMRGRxbuf        uint64 = 1 << 15
	FeatureVirtioV1        uint64 = 1 << 32 // VIRTIO_F_VERSION_1
	FeatureAccessPlatform  uint64 = 1 << 33

	// Features we offer to the frontend
	SupportedFeatures uint64 = FeatureVirtioV1 | FeatureMRGRxbuf |
		FeatureNetChecksum | FeatureNetHostTSO4 | FeatureNetHostTSO6 |
		FeatureNetGuestTSO4 | FeatureNetGuestTSO6
)

// Protocol features (negotiated with GET/SET_PROTOCOL_FEATURES).
const (
	ProtoFeatMQ         uint64 = 1 << 0  // multiqueue
	ProtoFeatReplyACK   uint64 = 1 << 3  // ACK on SET_OWNER etc.
	SupportedProtoFeats uint64 = 0       // PoC: no advanced protocol features
)

// MsgHdr is the fixed 12-byte header of each vhost-user message.
type MsgHdr struct {
	Request uint32
	Flags   uint32
	Size    uint32
}

// MemRegion describes a memory region of the guest.
type MemRegion struct {
	GuestPhysAddr uint64
	MemorySize    uint64
	UserspaceAddr uint64 // address in the QEMU process address space
	MmapOffset    uint64 // offset within the fd for mmap
}

// MemTable is the SET_MEM_TABLE payload.
type MemTable struct {
	NRegions uint32
	Padding  uint32
	Regions  [8]MemRegion // maximum 8 regions
}

// VringAddr is the SET_VRING_ADDR payload.
type VringAddr struct {
	Index     uint32
	Flags     uint32
	DescUAddr uint64 // descriptors table (userspace addr)
	UsedUAddr uint64 // used ring
	AvailUAddr uint64 // avail ring
	LogGAddr  uint64
}

// VringState is the payload of SET_VRING_NUM, SET_VRING_BASE and GET_VRING_BASE.
type VringState struct {
	Index uint32
	Num   uint32
}

// VringFile is the payload of SET_VRING_KICK/CALL/ERR (u64, bit 0 = invalid).
type VringFile struct {
	Index   uint32
	FDIndex uint32 // index in the attached fds; 0xFFFF = invalid
}
