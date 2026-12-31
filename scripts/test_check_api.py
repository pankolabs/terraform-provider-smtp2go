import unittest
from unittest.mock import patch

import check_api as api


class ContractTest(unittest.TestCase):
    def test_metadata_and_properties(self):
        schema = {"required": ["name", "description"],
                  "properties": {"description": {"type": "string", "example": "text"}}}
        before = api.contract(schema)
        schema["description"] = "new prose"
        schema["required"].reverse()
        schema["properties"]["description"]["example"] = "new example"
        self.assertEqual(before, api.contract(schema))
        schema["properties"]["description"]["type"] = "integer"
        self.assertNotEqual(before, api.contract(schema))

    def test_paths_and_auth(self):
        spec = {"openapi": "3.1.0", "paths": {"/old": {}, "/user": {"post": {}}},
                "components": {}, "servers": [], "security": []}
        before = api.snapshot(spec)
        spec.update(paths={"/new": {}, "/user": {"patch": {}}}, security=[{"key": []}])
        self.assertEqual(api.changes(before, api.snapshot(spec)),
                         ["- Added `/new`", "- Removed `/old`", "- Changed `/user`", "- Changed `shared`"])
        self.assertFalse(api.changes(before, before))
        for bad in ({}, {"/@mention": {}}, {"/bad\npath": {}}):
            with self.assertRaises(ValueError):
                api.snapshot(dict(spec, paths=bad))

    @patch("check_api.fetch")
    def test_discovery(self, fetch):
        registry = '"apiRegistries":[{"filename":"schema.json","uuid":"abc"}]'
        fetch.side_effect = [registry * 2, '{"paths":{}}', "missing", registry + registry.replace("abc", "xyz")]
        self.assertEqual(api.upstream(), {"paths": {}})
        for _ in range(2):
            with self.assertRaises(ValueError):
                api.upstream()
