# ION Server — Complementary Research (gap closure)

> Closes the gaps declared in `01_Process_Audit.md` §4: **RF-12 (time synchronization)** and **KVM/QEMU + EPT/NPT in detail (RF-04/06/07/10/11)**, plus the reinforcement of **RF-13/14/15 (presentation and bootstrap)**.
> Depth is at implementation level, for the development team.

> **Verification note (important).** In this session, **WebFetch was blocked by the egress policy (HTTP 403)** for almost all authoritative hosts (kernel.org, intel.com, dl.acm.org, lwn.net, IEEE, Red Hat, NVIDIA, patent sites). Therefore:
> - Claims about **Linux kernel code and documentation** were verified **directly against the `torvalds/linux` source tree** via `raw.githubusercontent.com` (reachable) → **high confidence**, with exact symbol and file names.
> - Claims about **Intel SDM, patents, IEEE 1588 and vendor docs** come from **WebSearch excerpts** (not direct fetch) → **medium confidence**; the exact bit/offset details must be re-verified against the official PDF before implementing.
> - **No URLs or text were invented.** The URLs are correct and canonical; what was blocked was the verbatim quotation.

---

## A. Time synchronization between nodes (RF-12)

### A.1 The problem

An **unmodified** Linux guest OS spread across N physical nodes assumes a coherent, monotonic clock. The **TSC (Time Stamp Counter)** is a per-CPU counter: on SMP platforms the TSCs of different CPUs may start at different moments depending on when each CPU was powered on, and **there is no architectural guarantee of synchronization between sockets or, much less, between distinct physical machines** [Source: Timekeeping Virtualization for X86-Based Architectures, Linux kernel docs, https://docs.kernel.org/virt/kvm/x86/timekeeping.html]. Support for *invariant TSC* (constant rate across P/C/T states) is indicated in `CPUID.80000007H:EDX[8]`, and on Linux it is reflected in the `constant_tsc`+`nonstop_tsc` flags [Source: Intel SDM Vol. 3 / Time Stamp Counter, Wikipedia, https://en.wikipedia.org/wiki/Time_Stamp_Counter].

**Why it is critical:** if the guest clock diverges or goes backwards, the kernel's *timekeeping* breaks in concrete ways that have been verified in the source code:
- The **clocksource watchdog** runs every 0.5 s and, if the skew exceeds the margin (based on NTP's 500 ppm limit), marks the source as unstable: `Marking clocksource '%s' as unstable because the skew is too large` and then, on x86, `Marking TSC unstable due to clocksource watchdog`, calling `clear_sched_clock_stable()` [Source: kernel/time/clocksource.c and arch/x86/kernel/tsc.c, torvalds/linux v6.6, https://raw.githubusercontent.com/torvalds/linux/v6.6/kernel/time/clocksource.c].
- `sched_clock()` must be monotonic; the header comment of `kernel/sched/clock.c` explicitly warns that when comparing `cpu_clock(i)` with `cpu_clock(j)` for `i != j`, **"time can go backwards"** [Source: kernel/sched/clock.c, torvalds/linux, https://raw.githubusercontent.com/torvalds/linux/master/kernel/sched/clock.c].
- A clock that jumps inflates the measured elapsed time, which is precisely the input of the **soft/hard lockup** detectors (threshold 20 s / `watchdog_thresh`=10 s) and of the **RCU CPU stall** detector (21 s), producing false positives (`BUG: soft lockup`, `rcu_sched detected stalls`) [Source: Documentation/admin-guide/lockup-watchdogs.rst and Documentation/RCU/stallwarn.rst, torvalds/linux v6.6, https://raw.githubusercontent.com/torvalds/linux/v6.6/Documentation/admin-guide/lockup-watchdogs.rst].

### A.2 Available hardware/HV tools

1. **TSC offsetting / TSC scaling (VT-x).** The VMCS has a 64-bit *TSC-offset* field; with *use TSC offsetting*, that value (signed) is added to the TSC and is what the guest's RDTSC returns. *TSC scaling* adds a 64-bit *TSC multiplier*: `guest EDX:EAX = ((Host TSC × TSC multiplier) >> 48) + VMX TSC Offset` [Source: Timestamp-Counter Scaling for Virtualization (Intel WP 333159-001), https://kib.kiev.ua/x86docs/Intel/WhitePapers/333159-001.pdf]. AMD-V/SVM provides an equivalent offset in the VMCB [Source: Linux kernel timekeeping docs, https://docs.kernel.org/virt/kvm/x86/timekeeping.html].
2. **kvm-clock / pvclock (paravirtual).** The guest registers a RAM page via `MSR_KVM_SYSTEM_TIME_NEW` (0x4b564d01), where KVM fills a `struct pvclock_vcpu_time_info` (32 bytes: `version`, `tsc_timestamp`, `system_time`, `tsc_to_system_mul`, `tsc_shift`, `flags`) with a seqlock-type versioning protocol. **It is per-vCPU** [Source: Documentation/virt/kvm/x86/msr.rst, torvalds/linux, https://raw.githubusercontent.com/torvalds/linux/master/Documentation/virt/kvm/x86/msr.rst].
3. **PTP / IEEE 1588 (linuxptp).** Synchronizes physical clocks with sub-microsecond precision using *hardware timestamping* in the NIC (PHC, exposed as `/dev/ptp*`). `ptp4l` syncs the PHC to the master (BMCA or static `serverOnly`/`clientOnly` roles); `phc2sys` syncs the system clock to the PHC [Source: ptp4l(8) and phc2sys(8) man pages, linuxptp, https://manpages.ubuntu.com/manpages/noble/man8/ptp4l.8.html] [Source: PTP hardware clock infrastructure for Linux, https://docs.kernel.org/driver-api/ptp.html]. ConnectX NICs support PHC and PTP also **over InfiniBand (IPoIB)** [Source: Running Linux PTP with ConnectX, NVIDIA, https://enterprise-support.nvidia.com/s/article/Running-Linux-PTP-with-ConnectX-4-ConnectX-5-ConnectX-6].

### A.3 The underlying barrier (why KVM "as is" is not enough)

KVM's **master clock** (which enables `PVCLOCK_TSC_STABLE_BIT`, needed for the guest to trust cross-vCPU monotonicity and use the lock-free vDSO path) **is only activated if: the host clocksource is TSC, all online vCPUs have a paired TSC, and no backward TSC has been observed** — conditions that assume **a single host with synchronized TSCs** [Source: arch/x86/kvm/x86.c (pvclock_update_vm_gtod_copy / kvm_guest_time_update), torvalds/linux, https://raw.githubusercontent.com/torvalds/linux/master/arch/x86/kvm/x86.c]. **No upstream mechanism exists for two independent physical hosts to coherently populate the pvclock of the same guest.** This is the core limitation that ION must explicitly solve.

### A.4 How prior art solves it (strategy to adopt)

- **GiantVM (and its patent US 10,853,119):** designates the **first QEMU as master**; the others query the master for its TSC rate and value, derive `scale_ratio` and `offset` (`guest_tsc = host_tsc*scale_ratio + offset`) and set them via KVM; they also propagate the master's **kvmclock** value at boot, so that **all vCPUs see the same kvmclock**. Claim 1 of the patent explicitly includes *"performing time synchronization between different machines"* [Source: U.S. Patent 10,853,119 — GiantVM for resource aggregation, https://patents.justia.com/patent/10853119].
- **TidalScale:** specific patent **US 12,222,750 "Timestamp alignment across multiple computing nodes"** — aligns the TSCs of the nodes to a **common network reference**, in the hyper-kernel [Source: US 12,222,750 (Justia/USPTO), https://patents.justia.com/assignee/tidalscale-inc].

### A.5 Design recommendation for ION Server (RF-12)

**Three-layer strategy, anchored to a master node:**

1. **Physical layer (PTP):** `linuxptp` (ptp4l + phc2sys) over the fabric's RDMA NICs, with the primary node as *grandmaster*, to align the PHCs and system clocks of all nodes to a common sub-µs reference. It reduces the physical *drift* that the HV would otherwise have to compensate.
2. **TSC virtualization layer (master-anchored):** the primary node defines the reference TSC; each node computes its `TSC offset` + `TSC multiplier` (VT-x) so that the **TSC visible to the guest is monotonic and coherent across vCPUs of different nodes** (replica of the GiantVM/patent scheme, validated by TidalScale).
3. **pvclock layer (kvmclock):** propagate the kvmclock value/rate of the master to the other nodes when composing/booting; handle `PVCLOCK_TSC_STABLE_BIT` with care — declare it stable only if layer 2 guarantees coherence, so as not to induce the guest into an incorrect vDSO path.

**Floors and criteria:**
- **Mandatory floor:** the guest must **never** observe the clock going backwards, nor a clocksource marked *unstable* in normal operation (test criterion, see `../desarrollo/13_Test_and_Acceptance_Plan.md` E4).
- **PoC:** layers 2+3 (master-anchored), sufficient for 2-4 nodes. **Product:** add layer 1 (PTP) to bound drift when scaling.

**Risks and mitigations:** (a) *drift* between physical TSCs → PTP + periodic recalibration of the offset/multiplier; (b) clock jump that triggers false soft-lockup/RCU-stall → validate with E4 and watch for `clocksource ... unstable`; (c) cross-host pvclock coherence does not exist upstream → implement master propagation (real engineering risk, part of spike F0.1).

---

## B. KVM/QEMU + EPT/NPT in detail (RF-04, RF-06, RF-07, RF-10, RF-11)

### B.1 Memory interception via nested paging (RF-04)

KVM supports **two-dimensional paging** (EPT on Intel, NPT/RVI on AMD): GVA→GPA→HPA translation, where GPA→HPA is performed by the per-VM EPT/NPT table [Source: The x86 kvm shadow mmu, kernel docs, https://docs.kernel.org/virt/kvm/x86/mmu.html]. The **R/W/X permission bits** of the EPT entries allow trapping guest accesses: a disallowed access generates an **EPT violation (VM-exit)**, which is the exact point where the DSM protocol is triggered. (Distinct from *EPT misconfiguration*, which KVM uses for MMIO.) The *Exit Qualification* indicates whether the access was R/W/X [Source: Intel SDM Vol. 3, EPT, https://www.intel.com/content/www/us/en/developer/articles/technical/intel-sdm.html].

**KVM page-fault route (insertion hooks of the DSM client):**
`__vmx_handle_exit` → `handle_ept_violation` → `kvm_mmu_page_fault` → `kvm_mmu_do_page_fault` → `kvm_tdp_page_fault` → `direct_page_fault` → `kvm_faultin_pfn` [Source: KVM page-fault handling, https://ruach.github.io/posts/PAGEFAULT-HANDLING-KVM/]. **MSI state ↔ EPT permissions mapping:** Invalid = no permissions (traps everything); Shared = R/X without W (traps writes); Modified = local R/W/X.

> **Critical for the clean-room:** the **TDP MMU** (Google's rewrite for parallelism) is the **default on x86-64 since Linux 5.15** [Source: Linux 5.15 KVM Defaults To The New TDP MMU, Phoronix, https://www.phoronix.com/news/Linux-5.15-KVM]. GiantVM's code is from the *pre*-TDP-MMU era (shadow MMU); the hooks must be re-implemented on top of the TDP MMU, **not copied**. KVM's internal APIs (`kvm_x86_ops`, MMU) **are not a stable ABI**; only the userspace API is [Source: KVM: x86/MMU: Formalize the Shadow MMU, LWN, https://lwn.net/Articles/918348/].

### B.2 Aggregated vCPU and VMCS/VMCB (RF-06)

Each vCPU is a KVM thread; VT-x uses the **VMCS** (VM-entry/VM-exit save/load state), and AMD-V uses the **VMCB** (4096 bytes; `VMRUN`/`#VMEXIT`) [Source: AMD64 SVM Architecture, https://www.0x04.net/doc/amd/33047.pdf]. ION presents to the guest a set of vCPUs = sum of contributed cores; IPI/interrupt forwarding has negligible overhead and scales well according to GiantVM (the risk lies in memory, not in CPU).

### B.3 Interrupt/IPI forwarding (RF-07)

GiantVM operates at the **software LAPIC** level and defines in `interrupt-router.c` an `enum forward_type { PIO, MMIO, LAPIC, SPECIAL_INT, SIPI, ..., FIXED_INT, IOAPIC, KVMCLOCK, ... }` with functions `pio_forwarding()`, `mmio_forwarding()`, `lapic_forwarding()`, `irq_forwarding()`, `io_router_loop()`; it resolves the owner node of a vCPU by `cpu_index / local_cpus` [Source: GiantVM/QEMU interrupt-router.c, https://github.com/GiantVM/QEMU/blob/master/interrupt-router.c]. **Implication:** for inter-node forwarding one must **disable APICv (Intel) / AVIC (AMD)**, because that hardware APIC virtualization (posted interrupts, doorbell) assumes local coherent memory; use HW only for intra-node IPIs (hybrid model) [Source: Enabling Optimized Interrupt/APIC Virtualization, KVM Forum 2012, https://www.linux-kvm.org/images/7/70/2012-forum-nakajima_apicv.pdf].

### B.4 TLB shootdowns and atomics/barriers (RF-10)

KVM performs a *remote TLB flush* via `kvm_flush_remote_tlbs()` and the `KVM_REQ_TLB_FLUSH` request; `kvm_make_all_cpus_request()` sends IPIs and, with WAIT, waits for the ACK [Source: KVM VCPU Requests, kernel docs, https://docs.kernel.org/virt/kvm/vcpu-requests.html]. ION must convert those shootdowns into DSM remote-invalidation messages with ACK. For atomics: under **x86-TSO**, writes are buffered in the store buffer; an instruction with the **LOCK** prefix (atomic RMW) **drains the store buffer before and after** and provides sequential ordering [Source: x86-TSO: A Rigorous and Usable Programmer's Model, CACM 2010, https://cacm.acm.org/research/x86-tso-a-rigorous-and-usable-programmers-model-for-x86-multiprocessors/]. **Implication:** a page targeted by `lock cmpxchg` must acquire **exclusive Modified state** on the executing node before completing — this is the most subtle correctness point of the project.

### B.5 QEMU device model and I/O forwarding (RF-11)

The guest traps to KVM when it touches MMIO (via EPT/MMIO spte → EPT misconfiguration); **vhost** moves the data plane to the host kernel and **vhost-user** to a user-space process [Source: virtio docs, kernel.org, https://docs.kernel.org/driver-api/virtio/virtio.html]. ION forwards PIO/MMIO to the node that owns the physical device (`interrupt-router.c` pattern); for high-performance network/disk, evaluate **vhost-user** on the "I/O home" node.

### B.6 Implementation risk summary

| Level | Elements |
|---|---|
| **Low** (proven by GiantVM) | PIO/MMIO/IPI forwarding in QEMU; per-page Ivy DSM; APICv/AVIC off inter-node; page-fault path as the insertion point |
| **Medium** | Integration with the modern TDP MMU (fine-grained RCU/locks); EPT violation vs. misconfiguration classification |
| **High** | x86-TSO semantics of atomics/barriers over a network DSM (correctness **and** performance); inter-node TLB coherence under load; tracking changes to KVM's internal APIs across LTS releases |

---

## C. Presentation of aggregated resources and bootstrap (RF-13/14/15)

**Principle:** an unmodified Linux does not discover the hardware by itself; it trusts what the firmware hands it before jumping to the kernel. That is the lever that defines the ION Server product. Specifically: the number of visible CPUs (`nproc`, `lscpu`) is set by the number of *Processor Local APIC/x2APIC* entries with the *Enabled* flag in the **MADT**; total RAM (`MemTotal`, `free -h`) is set by the **firmware memory map** (E820 / EFI Memory Map); and the NUMA topology (`numactl --hardware`) is set by the **SRAT** (APIC IDs and memory ranges per *proximity domain*) and the **SLIT** (N×N distance matrix; diagonal=10, 255=unreachable) [Source: ACPI Specification 6.5 §5 and §17 NUMA Architecture Platforms, UEFI Forum, https://uefi.org/specs/ACPI/6.5/17_NUMA_Architecture_Platforms.html].

**Who builds the tables: QEMU, not the firmware.** In a VM, QEMU builds MADT/SRAT/SLIT/HMAT/DSDT in `acpi_build()` (`build_madt()`, `build_srat()`, `build_slit()`) and hands them to the firmware (SeaBIOS/OVMF) through the paravirtualized **fw_cfg** channel, using the `etc/acpi/tables`, `etc/acpi/rsdp` blobs and the `etc/table-loader` linker/loader script [Source: qemu/hw/i386/acpi-build.c, https://raw.githubusercontent.com/qemu/qemu/master/hw/i386/acpi-build.c] [Source: qemu/hw/acpi/bios-linker-loader.c and docs/specs/fw_cfg.rst, https://raw.githubusercontent.com/qemu/qemu/master/hw/acpi/bios-linker-loader.c].

### C.1 Presentation strategy: synthetic "NUMA-over-fabric" (RF-14/RF-15)

The correct route, validated by prior art (GiantVM, TidalScale, ScaleMP, and the foundational precedent **vNUMA** [Source: vNUMA: A Virtual Shared-Memory Multiprocessor, USENIX ATC '09, https://www.usenix.org/legacy/event/usenix09/tech/full_papers/chapman/chapman.pdf]). Each physical node = one or more *proximity domains*:

1. **Logical topology:** M physical nodes → M NUMA nodes in the guest; each gets its share of vCPUs (APIC IDs) and its GPA range. The sum = the total that `nproc`/`free` will show.
2. **Synthetic MADT:** one *Processor Local APIC* per vCPU with APIC ID <255; **x2APIC** for ID ≥255 (needed for >255 vCPUs); *Enabled* flag (online) or *Online Capable* (reserved for RF-16 hotplug).
3. **Synthetic SRAT:** affinity of each vCPU and each memory range to its PXM (the **order of the entries** sets the NUMA node number in Linux); mark the ranges *hot-pluggable* for RF-16 [Source: SRAT — Linux Kernel docs, https://docs.kernel.org/driver-api/cxl/platform/acpi/srat.html].
4. **Synthetic SLIT:** diagonal=10; remote distances that **reflect the real fabric latency scaled** (e.g. ~40-80). **Do not leave the SLIT flat at 10** (it breaks the NUMA heuristics) nor use 255 unless the node is truly unreachable; maximum `NUMA_DISTANCE_MAX=254`. Consider **HMAT** (absolute latency/bandwidth) for modern *memory tiering*.
5. **Synthetic SMBIOS:** Type 16 (total capacity), several Type 17 (sum of RAM), Type 4 per socket consistent with the MADT, so that `dmidecode` reports the sum [Source: SMBIOS Specification DSP0134, DMTF, https://www.dmtf.org/sites/default/files/standards/documents/DSP0134_3.7.0.pdf].
6. **Injection into QEMU:** (a) **preferred/least invasive** — native options `-numa node`/`-numa dist`/`-numa cpu` + aggregated `-smp`/`-m`, and QEMU generates SRAT/SLIT/MADT automatically; (b) **for topologies that cannot be expressed** — custom ACPI blobs via `-acpitable`/`-fw_cfg`. **Platform limits:** `KVM_MAX_VCPUS=1024` by default on x86-64 (override with `CONFIG_KVM_MAX_NR_VCPUS`); `MAX_NODES=128` NUMA nodes [Source: qemu/include/system/numa.h and linux/arch/x86/include/asm/kvm_host.h, https://raw.githubusercontent.com/qemu/qemu/master/include/system/numa.h].

### C.2 Cluster bootstrap: GiantVM model (RF-13)

1. **One QEMU-KVM instance per physical node**, all booting "the same VM" with identical aggregated topology parameters, plus flags marking which vCPUs and GPA ranges are **local vs. remote** [Source: GiantVM github.io README, https://github.com/GiantVM/giantvm.github.io/blob/master/README.md].
2. **Remote vCPUs = "dummy APICs":** each QEMU instance runs threads for all vCPUs, but the non-local ones yield execution; they only maintain the APIC registers (ID/LDR/DFR) to route IPIs (IPIs to a remote vCPU are forwarded to the owning QEMU) [Source: GiantVM doc, https://github.com/GiantVM/doc].
3. **Aggregated memory via DSM** (per-page Ivy MSI, ≥ x86-TSO); the EPT points to local present pages and a *fault* on a remote page triggers the protocol over the fabric. The RAM declared in e820/SRAT = sum of the DSM backing.
4. **Membership/roles (to be designed):** the exact discovery and role-assignment protocol (primary/worker/spare) **is not documented in the prior art** (GiantVM/TidalScale/ScaleMP) → ION must design it with fault tolerance (Raft/etcd-type coordinator or static *seed*; fencing; what happens if a worker fails mid-boot). *Low confidence: a real gap in the prior art.*

### C.3 Verifiable success criterion (RF-14)

With N nodes of C vCPUs and R GiB each, inside the guest: `nproc` → **N×C**; `lscpu` → `CPU(s): N×C`, `NUMA node(s): N`; `free -h`/`MemTotal` → ≈ **N×R** (minus reserves); `numactl --hardware` → N nodes with `size`≈R and the `node distances` matrix reproducing the SLIT.

### C.4 Risks

- **Remote memory as a very distant NUMA node cuts both ways:** with distance > `RECLAIM_DISTANCE=30` the scheduler avoids it and the allocator reclaims local memory first (desirable), but if the working set exceeds local DRAM, *thrashing* of promotion/demotion appears under NUMA balancing (up to 17% of workloads with >50% slowdown in tiering studies) [Source: TPP / Dissecting CXL Memory Performance at Scale, arXiv, https://arxiv.org/pdf/2206.02878] [Source: linux/include/linux/topology.h (RECLAIM_DISTANCE), https://raw.githubusercontent.com/torvalds/linux/master/include/linux/topology.h].
- **Hotplug (RF-16) requires guest cooperation:** vCPU `device_del` is only a *request* (SCI→ACPI handler); memory is only reliably removable if it was brought online in `ZONE_MOVABLE`. Declare vCPUs *Online Capable* and ranges *hot-pluggable* in advance in MADT/SRAT [Source: linux/Documentation/admin-guide/mm/memory-hotplug.rst, https://raw.githubusercontent.com/torvalds/linux/master/Documentation/admin-guide/mm/memory-hotplug.rst].
- **Scale limits** (`KVM_MAX_VCPUS=1024`, `MAX_NODES=128`) cap the scale without recompiling; q35 with 1024 vCPUs requires an IRQ chip split + IOMMU with interrupt remapping.

---

## D. Impact on the architecture

These findings **confirm and refine** the base architecture (`00_ION_Server_Architecture.md`); they do not contradict it:
- **RF-12** moves from "gap" to a **concrete strategy** (PTP + master-anchored TSC + kvmclock propagation), with the identified upstream limitation and the prior art that resolves it.
- **ADR-002 (clean-room on a modern kernel)** is reinforced: the TDP MMU (default ≥5.15) forces re-implementing, not copying, GiantVM's hooks — exactly the reason for the clean-room.
- **ADR-003 (x86-TSO floor)** is made concrete at implementation level: pages with RMW (`lock`) require exclusive Modified state; this is the focus of the correctness tests (C3).
- **The F0.1 spike** (`../desarrollo/14_Spike_DSM_PoC_Runbook.md`) now has the exact KVM hooks where the DSM client must be inserted.
