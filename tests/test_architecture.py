"""Dependencies point inward, so that the conversation can be tested and changed on its own."""
import ast
import unittest
from pathlib import Path

PACKAGE = Path(__file__).resolve().parent.parent / "jarvis"
LAYERS = {"core": {"core"}, "settings": {"settings"}, "windows": {"core", "settings", "windows"}, "azure": {"core", "azure"},
          "audio": {"core", "settings", "windows", "audio"}, "screen": {"core", "windows", "screen"},
          "claude": {"core", "settings", "windows", "claude"}, "reviews": {"core", "settings", "azure", "claude", "reviews"},
          "desks": {"core", "settings", "windows", "azure", "claude", "desks"}}


def imported_parts(file):
    modules = [node.module for node in ast.walk(ast.parse(file.read_text())) if isinstance(node, ast.ImportFrom) and node.module]
    return {module.split(".")[1] for module in modules if module.startswith("jarvis.")}


class DependencyTest(unittest.TestCase):
    def test_each_part_uses_only_the_parts_below_it(self):
        for part, allowed in LAYERS.items():
            for file in PACKAGE.glob(f"{part}.py") if (PACKAGE / f"{part}.py").exists() else (PACKAGE / part).glob("*.py"):
                with self.subTest(file.name):
                    self.assertLessEqual(imported_parts(file), allowed)
