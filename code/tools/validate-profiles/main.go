// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// validate-profiles checks the consistency of machine-profiles.yaml (US-112).
// No external dependencies: line-by-line YAML parser.
// Usage: go run ./tools/validate-profiles/ [--profiles=path]
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Profile struct {
	Name            string
	Description     string
	VCPUs           int
	RAMGiB          int
	NUMANodes       int
	DiskGiB         int
	MinDSMNodes     int
	MaxVCPUsPerNode int
}

// parseProfiles extracts the profiles from the machine-profiles YAML without external libraries.
func parseProfiles(path string) ([]Profile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var profiles []Profile
	var cur *Profile
	inConstraints := false

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		// Start of a new profile
		if strings.HasPrefix(trimmed, "- name:") {
			if cur != nil {
				profiles = append(profiles, *cur)
			}
			cur = &Profile{}
			cur.Name = strings.TrimSpace(strings.TrimPrefix(trimmed, "- name:"))
			inConstraints = false
			continue
		}
		if cur == nil {
			continue
		}

		if strings.HasPrefix(trimmed, "constraints:") {
			inConstraints = true
			continue
		}

		key, val, ok := parseKV(trimmed)
		if !ok {
			continue
		}

		if inConstraints {
			switch key {
			case "min_dsm_nodes":
				cur.MinDSMNodes, _ = strconv.Atoi(val)
			case "max_vcpus_per_node":
				cur.MaxVCPUsPerNode, _ = strconv.Atoi(val)
			}
		} else {
			switch key {
			case "description":
				cur.Description = strings.Trim(val, `"`)
			case "vcpus":
				cur.VCPUs, _ = strconv.Atoi(val)
			case "ram_gib":
				cur.RAMGiB, _ = strconv.Atoi(val)
			case "numa_nodes":
				cur.NUMANodes, _ = strconv.Atoi(val)
			case "disk_gib":
				cur.DiskGiB, _ = strconv.Atoi(val)
			}
		}
	}
	if cur != nil {
		profiles = append(profiles, *cur)
	}
	return profiles, scanner.Err()
}

func parseKV(line string) (key, val string, ok bool) {
	idx := strings.Index(line, ":")
	if idx < 0 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:idx])
	val = strings.TrimSpace(line[idx+1:])
	// ignore comment lines
	if strings.HasPrefix(key, "#") {
		return "", "", false
	}
	return key, val, true
}

func validate(p Profile) []string {
	var errs []string
	if p.Name == "" {
		errs = append(errs, "name vacío")
	}
	if p.VCPUs <= 0 {
		errs = append(errs, fmt.Sprintf("vcpus=%d debe ser >0", p.VCPUs))
	}
	if p.RAMGiB <= 0 {
		errs = append(errs, fmt.Sprintf("ram_gib=%d debe ser >0", p.RAMGiB))
	}
	if p.NUMANodes < 2 {
		errs = append(errs, fmt.Sprintf("numa_nodes=%d debe ser >=2 (mínimo 2 nodos DSM)", p.NUMANodes))
	}
	if p.DiskGiB <= 0 {
		errs = append(errs, fmt.Sprintf("disk_gib=%d debe ser >0", p.DiskGiB))
	}
	if p.MinDSMNodes < 2 {
		errs = append(errs, fmt.Sprintf("constraints.min_dsm_nodes=%d debe ser >=2", p.MinDSMNodes))
	}
	if p.MinDSMNodes > p.NUMANodes {
		errs = append(errs, fmt.Sprintf("constraints.min_dsm_nodes=%d excede numa_nodes=%d", p.MinDSMNodes, p.NUMANodes))
	}
	if p.MaxVCPUsPerNode <= 0 {
		errs = append(errs, fmt.Sprintf("constraints.max_vcpus_per_node=%d debe ser >0", p.MaxVCPUsPerNode))
	}
	if maxV := p.NUMANodes * p.MaxVCPUsPerNode; p.VCPUs > maxV {
		errs = append(errs, fmt.Sprintf("vcpus=%d excede numa_nodes(%d)*max_vcpus_per_node(%d)=%d",
			p.VCPUs, p.NUMANodes, p.MaxVCPUsPerNode, maxV))
	}
	if p.NUMANodes > 0 && p.RAMGiB%p.NUMANodes != 0 {
		errs = append(errs, fmt.Sprintf("ram_gib=%d no divisible por numa_nodes=%d (distribución NUMA uniforme)",
			p.RAMGiB, p.NUMANodes))
	}
	return errs
}

func main() {
	path := flag.String("profiles", "deploy/lab/machine-profiles.yaml", "ruta al archivo de perfiles")
	flag.Parse()

	profiles, err := parseProfiles(*path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error leyendo %s: %v\n", *path, err)
		os.Exit(1)
	}
	if len(profiles) == 0 {
		fmt.Fprintln(os.Stderr, "no se encontraron perfiles en", *path)
		os.Exit(1)
	}

	seen := map[string]bool{}
	exitCode := 0
	for _, p := range profiles {
		if seen[p.Name] {
			fmt.Fprintf(os.Stderr, "ERROR: perfil duplicado %q\n", p.Name)
			exitCode = 1
		}
		seen[p.Name] = true
		if errs := validate(p); len(errs) > 0 {
			for _, e := range errs {
				fmt.Fprintf(os.Stderr, "FAIL [%s]: %s\n", p.Name, e)
			}
			exitCode = 1
		} else {
			fmt.Printf("OK   [%-8s] %2dvCPU  %3dGiB RAM  %d NUMA  %3dGiB disk\n",
				p.Name, p.VCPUs, p.RAMGiB, p.NUMANodes, p.DiskGiB)
		}
	}
	os.Exit(exitCode)
}
