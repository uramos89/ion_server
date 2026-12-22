# -*- coding: utf-8 -*-
"""Construye agent_output desde los artefactos reales de pmo/ y corre la suite.

Valida (a) la estructura del contrato + backlog + ISO con la suite, y (b) TODAS
las spec.md de specs/ (no solo la primera) con los mismos checks de presencia de
secciones, para no sobre-señalizar la madurez del conjunto.
"""
import glob
import json
import os

from scrum_sdd_validator import ScrumSDDValidator

BASE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

spec = open(os.path.join(BASE, "specs/001-dsm-derisk-spike/spec.md"), encoding="utf-8").read()
plan = open(os.path.join(BASE, "specs/001-dsm-derisk-spike/plan.md"), encoding="utf-8").read()
sprint = json.load(open(os.path.join(BASE, "01_requirements/sprints/sprint_01/sprint_backlog.json"), encoding="utf-8"))
iso = json.load(open(os.path.join(BASE, "iso_compliance_map.json"), encoding="utf-8"))

# map work_attribution -> assigned_to para la suite (Sprint 1 = HUMAN)
sb = []
for s in sprint["stories"]:
    it = dict(s)
    it["assigned_to"] = {"HUMAN": "HUMAN", "AI": "AI", "AI_ASSIST": "HUMAN"}.get(s.get("work_attribution"), "HUMAN")
    sb.append(it)

agent_output = {
    "sprint_backlog": sb,
    "spec_artifacts": {"specifications": [spec], "technical_plans": [plan]},
    "iso_compliance_map": iso,
}
validator = ScrumSDDValidator(iso_standards=["9001", "25000", "27001", "42001", "21500", "29148"])
report = validator.run_full_validation(agent_output)

# (b) Validar TODAS las specs (no solo la primera), de forma honesta.
all_specs = sorted(glob.glob(os.path.join(BASE, "specs", "*", "spec.md")))
specs_results = []
specs_all_ok = True
for path in all_specs:
    name = os.path.basename(os.path.dirname(path))
    ok, errs = validator.validate_spec_md(open(path, encoding="utf-8").read())
    specs_results.append((name, ok, errs))
    specs_all_ok = specs_all_ok and ok

print("===== SCRUM+SDD AGENT VALIDATION REPORT (ION Server) =====")
for k, v in report.items():
    print(f"{k}: {v}")

print(f"\n----- Validacion de TODAS las specs ({len(all_specs)}) -----")
for name, ok, errs in specs_results:
    status = "OK" if ok else "FALLA"
    print(f"  [{status}] {name}" + ("" if ok else f"  -> {errs}"))
print(f"specs_all_ok: {specs_all_ok}  ({sum(1 for _, ok, _ in specs_results if ok)}/{len(specs_results)})")

overall = bool(report.get("overall_success")) and specs_all_ok
print(f"\noverall_success (contrato + TODAS las specs): {overall}")
