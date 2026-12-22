// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package vhostuser implementa un backend vhost-user (US-062, RF-11) que
// conecta la NIC virtual del huésped (virtio-net) a un dispositivo TAP del
// nodo dueño. QEMU inicia como frontend y conecta al socket Unix del backend.
//
// Protocolo: vhost-user spec 1.4 (https://qemu-project.gitlab.io/qemu/interop/vhost-user.html)
// Mensajes soportados: negociación de features, memoria, vring setup, datos RX/TX.
package vhostuser

// ─── Tipos de mensaje vhost-user ─────────────────────────────────────────────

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

// Flags del header (bits 0-1 = versión = 1, bit 2 = reply, bit 3 = need_reply).
const (
	FlagVersion   uint32 = 0x1
	FlagReply     uint32 = 0x4
	FlagNeedReply uint32 = 0x8
)

// Features virtio (bit positions en el u64 de features).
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

	// Features que ofrecemos al frontend
	SupportedFeatures uint64 = FeatureVirtioV1 | FeatureMRGRxbuf |
		FeatureNetChecksum | FeatureNetHostTSO4 | FeatureNetHostTSO6 |
		FeatureNetGuestTSO4 | FeatureNetGuestTSO6
)

// Protocol features (negociados con GET/SET_PROTOCOL_FEATURES).
const (
	ProtoFeatMQ         uint64 = 1 << 0  // multiqueue
	ProtoFeatReplyACK   uint64 = 1 << 3  // ACK en SET_OWNER etc.
	SupportedProtoFeats uint64 = 0       // PoC: sin protocol features avanzadas
)

// MsgHdr es el header fijo de 12 bytes de cada mensaje vhost-user.
type MsgHdr struct {
	Request uint32
	Flags   uint32
	Size    uint32
}

// MemRegion describe una región de memoria del huésped.
type MemRegion struct {
	GuestPhysAddr uint64
	MemorySize    uint64
	UserspaceAddr uint64 // dirección en el espacio del proceso QEMU
	MmapOffset    uint64 // offset dentro del fd para mmap
}

// MemTable es el payload de SET_MEM_TABLE.
type MemTable struct {
	NRegions uint32
	Padding  uint32
	Regions  [8]MemRegion // máximo 8 regiones
}

// VringAddr es el payload de SET_VRING_ADDR.
type VringAddr struct {
	Index     uint32
	Flags     uint32
	DescUAddr uint64 // descriptors table (userspace addr)
	UsedUAddr uint64 // used ring
	AvailUAddr uint64 // avail ring
	LogGAddr  uint64
}

// VringState es el payload de SET_VRING_NUM, SET_VRING_BASE, GET_VRING_BASE.
type VringState struct {
	Index uint32
	Num   uint32
}

// VringFile es el payload de SET_VRING_KICK/CALL/ERR (u64, bit 0 = invalid).
type VringFile struct {
	Index   uint32
	FDIndex uint32 // índice en los fds adjuntos; 0xFFFF = inválido
}
