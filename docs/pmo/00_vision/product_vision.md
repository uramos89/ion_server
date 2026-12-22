# Product Vision — ION Server

## Vision
Enable an **unmodified monolithic application** to consume the **sum** of CPU, RAM and I/O of several physical machines as if they were one, through an **inverse (many-to-one) hypervisor** on which an unmodified Linux boots. It is *virtual scale-up over scale-out hardware* — the TidalScale/ScaleMP/GiantVM model.

## For whom (target workloads)
**Compute/memory-intensive** workloads with **low-to-moderate I/O** and partitionable by locality: in-memory databases (SAP HANA, Oracle, Redis), *batch* analytics, simulation, *batch* ML. **NOT** for interactive or latency-sensitive workloads (hard physical constraint, ERS §7.1).

## Value proposition
- Run problems that **do not fit on a single server** without rewriting the application to distribute it (unlike Kubernetes/Slurm/MPI).
- Availability as a differentiator (predictive detection + hot-spare, TidalGuard style).

## What defines success
`nproc`, `lscpu`, `free -h`, `/proc/meminfo` inside the guest report the **aggregate**, and a monolithic app consumes memory from several nodes without corruption (ERS criteria C1-C3).

## The risk that governs everything
The **network-coherent DSM** is the bottleneck and the determinant of feasibility. That is why the project is *gate-driven*: the first milestone is the **DSM de-risk spike** (Gate 0).

## Anti-vision (what we are NOT)
It is not process migration (MOSIX), not a distributed computing framework (K8s/Slurm/MPI/Ray), and not for interactive workloads.
