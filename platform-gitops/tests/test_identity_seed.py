import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from test_deploy_go_sdk_v1_manifests import ROOT, layers

SCRIPT = ROOT / "scripts/check_identity_seed.py"


def check(root):
    return subprocess.run([sys.executable, str(SCRIPT), str(root)], capture_output=True, text=True)


class IdentitySeed(unittest.TestCase):
    def test_no_manifest_or_render_enables_the_admin_seed(self):
        res = check(ROOT)
        self.assertEqual(res.returncode, 0, res.stdout)
        with tempfile.TemporaryDirectory() as tmp:
            for env in ("local", "staging", "prod"):
                cmd = ["helm", "template", "team-identity", str(ROOT / "charts/service")]
                for f in layers("team-identity", env):
                    cmd += ["-f", str(f)]
                out = subprocess.run(cmd, capture_output=True, text=True, check=True).stdout
                self.assertIn("name: team-identity", out)
                (Path(tmp) / f"{env}.yaml").write_text(out)
            res = check(tmp)
            self.assertEqual(res.returncode, 0, res.stdout)

    def test_seed_check_rejects_enabled_seed_and_password_literal(self):
        samples = {
            "inline.yaml": 'env:\n  SEED_ADMIN_ENABLED: "true"\n',
            "named.yaml": "- name: SEED_ADMIN_PASSWORD\n  value: crafted-bad-sample\n",
        }
        for name, text in samples.items():
            with self.subTest(sample=name), tempfile.TemporaryDirectory() as tmp:
                (Path(tmp) / name).write_text(text)
                res = check(tmp)
                self.assertEqual(res.returncode, 1, res.stdout)
                self.assertIn(name, res.stdout)


if __name__ == "__main__":
    unittest.main()
