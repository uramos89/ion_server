# -*- coding: utf-8 -*-
"""Validation suite for the Scrum Master + SDD agent with ISO (provided in the contract)."""
import re
from typing import Dict, Any, List, Tuple

class ScrumSDDValidator:
    def __init__(self, iso_standards: List[str] = None):
        self.iso_standards = iso_standards or ["9001", "25000", "21500"]

    def validate_contract_structure(self, agent_output: Dict[str, Any]) -> Tuple[bool, List[str]]:
        errors = []
        for req in ["sprint_backlog", "spec_artifacts", "iso_compliance_map"]:
            if req not in agent_output:
                errors.append(f"Missing required section: {req}")
        if "specifications" not in agent_output.get("spec_artifacts", {}):
            errors.append("spec_artifacts must contain 'specifications' list")
        return len(errors) == 0, errors

    def validate_spec_md(self, spec_md: str) -> Tuple[bool, List[str]]:
        errors = []
        required = {
            "user_scenarios": r"(?i)user\s*scenarios?|User\s*Story",
            "acceptance_scenarios": r"(?i)acceptance\s*scenarios?|Given/When/Then",
            "functional_requirements": r"FR-\d+",
            "success_criteria": r"(?i)success\s*criteria?",
            "edge_cases": r"(?i)edge\s*cases?",
        }
        for name, pat in required.items():
            if not re.search(pat, spec_md):
                errors.append(f"Spec missing required section: {name}")
        return len(errors) == 0, errors

    def validate_plan_md(self, plan_md: str) -> Tuple[bool, List[str]]:
        errors = []
        for pat in [r"(?i)research|technical\s*unknowns?",
                    r"(?i)technical\s*stack|architecture",
                    r"(?i)task\s*breakdown|implementation\s*plan"]:
            if not re.search(pat, plan_md):
                errors.append(f"Plan missing required section matching: {pat}")
        return len(errors) == 0, errors

    def validate_sprint_backlog(self, backlog: List[Dict[str, Any]]) -> Tuple[bool, List[str]]:
        errors = []
        for item in backlog:
            if "acceptance_criteria" not in item:
                errors.append(f"Backlog item {item.get('id','unknown')} missing acceptance_criteria")
            if item.get("assigned_to") == "AI" and not item.get("prompt_ready"):
                errors.append(f"AI task {item.get('id')} is not prompt-ready")
        return len(errors) == 0, errors

    def validate_iso_compliance(self, compliance_map: Dict[str, Any]) -> Tuple[bool, List[str]]:
        errors = []
        for std in self.iso_standards:
            if std not in compliance_map:
                errors.append(f"Missing ISO {std} compliance mapping in output")
            elif not compliance_map[std].get("evidence", []):
                errors.append(f"No evidence provided for ISO {std} compliance")
        return len(errors) == 0, errors

    def run_full_validation(self, agent_output: Dict[str, Any]) -> Dict[str, Any]:
        r = {"structure_ok": False,"spec_ok": False,"plan_ok": False,"backlog_ok": False,"iso_ok": False,"errors": [],"warnings": []}
        ok, e = self.validate_contract_structure(agent_output); r["structure_ok"]=ok; r["errors"]+=e
        if ok:
            specs = agent_output["spec_artifacts"].get("specifications", [])
            if specs:
                ok2,e2 = self.validate_spec_md(specs[0]); r["spec_ok"]=ok2; r["errors"]+=e2
            plans = agent_output["spec_artifacts"].get("technical_plans", [])
            if plans:
                ok3,e3 = self.validate_plan_md(plans[0]); r["plan_ok"]=ok3; r["errors"]+=e3
            ok4,e4 = self.validate_sprint_backlog(agent_output.get("sprint_backlog", [])); r["backlog_ok"]=ok4; r["errors"]+=e4
            ok5,e5 = self.validate_iso_compliance(agent_output.get("iso_compliance_map", {})); r["iso_ok"]=ok5; r["errors"]+=e5
        r["overall_success"] = all([r["structure_ok"], r["spec_ok"], r["plan_ok"], r["backlog_ok"], r["iso_ok"]])
        return r
