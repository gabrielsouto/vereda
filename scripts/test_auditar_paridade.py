"""Testes do gate de cobertura, sem dependência de Git ou PHP."""
import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("audit", Path(__file__).with_name("auditar-paridade-instalacao.py"))
audit = importlib.util.module_from_spec(spec)
spec.loader.exec_module(audit)


class CoverageTest(unittest.TestCase):
    def fixture(self):
        return {
            "esqueleto": {"config/app.php": {"item": "IP-02"}},
            "comandos": {
                mode: {"version": {"item": "IP-03", "ajuda": "Options:\n  --help  Help"}}
                for mode in ("dev", "producao")
            },
            "api": {"src/Client.php": {"item": "IP-12", "simbolos": ["Client::get()", "Client::post()"]}},
        }

    def test_only_exact_verified_claims_count(self):
        result = audit.coverage(self.fixture(), [
            {"item": "IP-12", "status": "verificado", "covers": ["api:src/Client.php:Client::get()"]},
            {"item": "IP-12", "status": "parcial", "covers": ["api:src/Client.php:Client::post()"]},
        ])
        self.assertEqual(result["total"], 7)
        self.assertEqual(result["verified"], 1)
        self.assertEqual(result["missing"], 6)
        self.assertIn("api:src/Client.php:Client::post()", result["missing_keys"])

    def test_wildcard_and_wrong_item_rejected(self):
        for key, item in [("api:*", "IP-12"), ("api:src/Client.php:Client::get()", "IP-01")]:
            with self.assertRaises(ValueError):
                audit.coverage(self.fixture(), [{"item": item, "status": "verificado", "covers": [key]}])

    def test_complete_inventory(self):
        entries = [
            {"item": item, "status": "verificado", "covers": [key]}
            for key, item in audit.inventory_keys(self.fixture()).items()
        ]
        self.assertEqual(audit.coverage(self.fixture(), entries)["missing"], 0)


if __name__ == "__main__":
    unittest.main()
