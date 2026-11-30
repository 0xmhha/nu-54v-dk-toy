"""Check that the CI groups of the commercial gate run every test exactly once."""

import ast
import functools
import json
from pathlib import Path
import subprocess
import unittest

import test_commercial_integrations as gate

ROOT = Path(__file__).resolve().parents[1]
SOURCE = Path(gate.__file__).read_text()
# Calls that run tests whose results the gate requires.
RUNNERS = {"verified_test", "verify_composition", "run_upgrade"}


def unit_function_names():
    return {(unit.func if isinstance(unit, functools.partial) else unit).__name__ for unit in gate.UNITS.values()}


def calls_by_function():
    calls = {}
    for node in ast.parse(SOURCE).body:
        if isinstance(node, ast.FunctionDef):
            calls[node.name] = {call.func.id for call in ast.walk(node)
                                if isinstance(call, ast.Call) and isinstance(call.func, ast.Name)}
    return calls


class CommercialGroupsTest(unittest.TestCase):
    def test_every_unit_belongs_to_exactly_one_group(self):
        assigned = [name for units in gate.GROUPS.values() for name in units]
        self.assertEqual(sorted(name for name in set(assigned) if assigned.count(name) > 1), [], "assigned twice")
        self.assertEqual(sorted(set(gate.UNITS) - set(assigned)), [], "in no group")
        self.assertEqual(sorted(set(assigned) - set(gate.UNITS)), [], "not a unit")
        for group, units in gate.GROUPS.items():
            self.assertTrue(units, group)

    def test_groups_together_select_the_whole_gate_in_order(self):
        whole = gate.selected_units(None)
        self.assertEqual(whole, list(gate.UNITS))
        parts = [gate.selected_units(group) for group in gate.GROUPS]
        self.assertEqual(sorted(name for part in parts for name in part), sorted(whole))
        for part in parts:
            self.assertEqual(part, [name for name in whole if name in part])

    def test_every_daemon_scenario_is_a_unit(self):
        self.assertEqual(len({scenario for _, scenario, _ in gate.DAEMON_SCENARIOS}), len(gate.DAEMON_SCENARIOS))
        for _, scenario, _ in gate.DAEMON_SCENARIOS:
            self.assertIn("daemon:" + scenario, gate.UNITS)

    def test_tests_run_only_inside_units(self):
        # A required test added outside a unit would run in no CI group, so the gate refuses it.
        calls = calls_by_function()
        units = unit_function_names()
        self.assertFalse(calls["main"] & (RUNNERS | units), "main must run tests only through UNITS")
        runners = {name for name, called in calls.items() if called & RUNNERS and name not in RUNNERS}
        for name in sorted(runners - units):
            callers = {caller for caller, called in calls.items() if name in called}
            with self.subTest(helper=name):
                self.assertTrue(callers, "helper is never called")
                self.assertLessEqual(callers, units, "helper is called outside a unit")

    def test_ci_runs_each_group_once(self):
        workflow = json.loads(subprocess.check_output(
            ["ruby", "-rjson", "-ryaml", "-e", "puts JSON.generate(YAML.safe_load(File.read(ARGV[0])))",
             ROOT / ".github/workflows/ci.yml"], text=True))
        matrix = workflow["jobs"]["commercial-integration"]["strategy"]["matrix"]["include"]
        self.assertEqual(sorted(entry["group"] for entry in matrix), sorted(gate.GROUPS))
        result = workflow["jobs"]["commercial-integration-result"]
        self.assertEqual(result["name"], "Strict commercial PostgreSQL and Anvil integration")
        self.assertEqual(set(result["needs"]), {name for name in workflow["jobs"]
                                                if name.startswith("commercial-integration") and name != "commercial-integration-result"})


if __name__ == "__main__":
    unittest.main()
