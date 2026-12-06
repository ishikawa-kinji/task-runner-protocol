"""Automatisierte Tests für die idiomatische Python-Variante (ohne Registry-Schreibzugriffe)."""

from __future__ import annotations

import importlib.util
import io
import json
import logging
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
import zipapp
from pathlib import Path
from unittest import mock

PY_IDIOMATIC_DIR = Path(__file__).resolve().parent.parent
SRC_DIR = PY_IDIOMATIC_DIR / "src"
TASKS_DIR = PY_IDIOMATIC_DIR / "tasks"
DIST_DIR = PY_IDIOMATIC_DIR / "dist"

if str(SRC_DIR) not in sys.path:
    sys.path.insert(0, str(SRC_DIR))

from trp.cli import main as cli_main  # noqa: E402
from trp.cli import resolve_host_paths  # noqa: E402
from trp.errors import InvalidUrlError, TaskExecutionError, TaskNotFoundError, TrpError  # noqa: E402
from trp.models import TaskContext  # noqa: E402
from trp.plugins import discover_tasks, execute_task, resolve_plugin_path  # noqa: E402
from trp.protocol import is_valid_task_name, normalize_task_name, parse_url  # noqa: E402
from trp.registry import (  # noqa: E402
    RegistrationStatus,
    format_execution_command,
    get_registration_status,
    resolve_pythonw_executable,
)
from trp.ui import ConsoleUI, MessageBoxUI  # noqa: E402


class ProtocolEafpTests(unittest.TestCase):
    def test_parse_valid_url_and_multivalue_query(self) -> None:
        url = parse_url("TRP://play-video/?filepath=D%3A%5CVideos%5CF.mp4&Tag=py&tag=idiomatic&fullscreen")
        self.assertEqual(url.protocol, "trp")
        self.assertEqual(url.task_name, "play_video")

        ctx = TaskContext("trp", url.task_name, url.raw_task_path, url.raw_url, url.values, Path("."), logging.getLogger("t"))
        self.assertEqual(ctx.arg("FILEPATH"), r"D:\Videos\F.mp4")
        self.assertEqual(ctx.args("TAG"), ("py", "idiomatic"))
        self.assertEqual(ctx.arg("tag"), "idiomatic")
        self.assertTrue(ctx.bool_arg("fullscreen"))

    def test_invalid_urls_raise_invalid_url_error(self) -> None:
        bad_urls = [
            "",
            "   ",
            "kein_protokoll",
            "http://example",
            "trp://",
            "trp:///",
            "trp://../evil",
            r"trp://a\b",
            "trp://bad$name",
            "trp://example?a=%2",
            "trp://example?a=%ZZ",
            "trp://example?a=%FF%FE",
        ]
        for raw in bad_urls:
            with self.subTest(raw=raw):
                with self.assertRaises(InvalidUrlError):
                    parse_url(raw)

    def test_normalize_helpers(self) -> None:
        self.assertTrue(is_valid_task_name("a.b_1"))
        self.assertFalse(is_valid_task_name("a..b"))
        self.assertEqual(normalize_task_name("tools/my-task/"), "tools.my_task")


class AstDiscoveryAndPluginsTests(unittest.TestCase):
    def test_ast_discovery_never_executes_plugin_code(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            tasks_dir = base / "tasks"
            tasks_dir.mkdir()

            # Top-Level Exception darf bei discover_tasks() NICHT ausgelöst werden, da nur ast.parse genutzt wird.
            (tasks_dir / "task.side_effect.py").write_text(
                "\n".join(
                    [
                        '"""Statisch gelesene Beschreibung ohne Code-Ausführung."""',
                        "",
                        'raise RuntimeError("SIDE_EFFECT_EXECUTED")',
                        "",
                        "def run(ctx):",
                        "    return 'ok'",
                    ]
                ),
                encoding="utf-8",
            )
            (tasks_dir / "task.no_run.py").write_text('"""Kein Einstieg."""\nVALUE = 1\n', encoding="utf-8")
            (tasks_dir / "task.syntax_err.py").write_text("def run(:\n    pass\n", encoding="utf-8")

            infos = discover_tasks(base)
            by_name = {info.name: info for info in infos}

            self.assertIsNone(by_name["side_effect"].error)
            self.assertEqual(by_name["side_effect"].description, "Statisch gelesene Beschreibung ohne Code-Ausführung.")
            self.assertIn("run(ctx)", by_name["no_run"].error or "")
            self.assertIn("Syntaxfehler", by_name["syntax_err"].error or "")
            self.assertFalse((tasks_dir / "__pycache__").exists())

    def test_priority_subfolder_dataclass_logging_and_errors(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            sub_dir = base / "tasks" / "dc_sub"
            sub_dir.mkdir(parents=True)

            (sub_dir / "local_mod_idiomatic.py").write_text(
                "def fmt(x: str) -> str:\n    return f'Idiomatic:{x}'\n",
                encoding="utf-8",
            )
            (sub_dir / "task.dc_sub.py").write_text(
                "\n".join(
                    [
                        '"""Dataclass + Logger + Helper"""',
                        "from dataclasses import dataclass",
                        "import local_mod_idiomatic",
                        "from trp import TrpError",
                        "",
                        "@dataclass",
                        "class Box:",
                        "    val: str",
                        "",
                        "def run(ctx):",
                        "    if ctx.bool_arg('boom'):",
                        "        raise TrpError('gezielter Abbruch', exit_code=7)",
                        "    b = Box(ctx.arg('who', 'Gast') or 'Gast')",
                        "    ctx.logger.info('logged:%s', b.val)",
                        "    return local_mod_idiomatic.fmt(b.val)",
                    ]
                ),
                encoding="utf-8",
            )

            log_stream = io.StringIO()
            logger = logging.getLogger("test.dc_sub")
            logger.handlers.clear()
            logger.setLevel(logging.INFO)
            handler = logging.StreamHandler(log_stream)
            logger.addHandler(handler)

            url = parse_url("trp://dc_sub?who=Py314")
            code, msg = execute_task(url, base, logger)
            self.assertEqual(code, 0)
            self.assertEqual(msg, "Idiomatic:Py314")
            self.assertIn("logged:Py314", log_stream.getvalue())
            self.assertFalse((sub_dir / "__pycache__").exists())

            with self.assertRaises(TrpError) as ctx_err:
                execute_task(parse_url("trp://dc_sub?boom"), base, logger)
            self.assertEqual(ctx_err.exception.exit_code, 7)

            with self.assertRaises(TaskNotFoundError):
                resolve_plugin_path(base, "missing_task")

            # Nicht-0 Rückgabewert -> TaskExecutionError mit Exit-Code
            (base / "tasks" / "task.rc.py").write_text("def run(ctx):\n    return 5\n", encoding="utf-8")
            with self.assertRaises(TaskExecutionError) as rc_err:
                execute_task(parse_url("trp://rc"), base, logger)
            self.assertEqual(rc_err.exception.exit_code, 5)
            handler.close()


class PlayVideoIdiomaticTests(unittest.TestCase):
    @staticmethod
    def _load_module():
        path = TASKS_DIR / "task.play_video.py"
        spec = importlib.util.spec_from_file_location("_test_idiomatic_play_video", path)
        assert spec is not None and spec.loader is not None
        mod = importlib.util.module_from_spec(spec)
        sys.modules["_test_idiomatic_play_video"] = mod
        spec.loader.exec_module(mod)
        return mod

    def tearDown(self) -> None:
        sys.modules.pop("_test_idiomatic_play_video", None)

    def test_resolve_media_path_and_mocked_vlc(self) -> None:
        mod = self._load_module()
        with tempfile.TemporaryDirectory() as tmp:
            meta_file = Path(tmp) / "meta.json"
            meta_file.write_text(json.dumps({"42": {"file": r"E:\Videos\Demo.mkv"}}), encoding="utf-8")

            ctx = TaskContext(
                "trp", "play_video", "play_video", "trp://play_video",
                {"type": ("movie",), "id": ("42",), "meta": (str(meta_file),), "fullscreen": ("1",)},
                Path(tmp), logging.getLogger("test.pv"),
            )
            self.assertEqual(mod._resolve_media_path(ctx), r"E:\Videos\Demo.mkv")

            ctx_bad = TaskContext("trp", "play_video", "play_video", "trp://play_video", {}, Path(tmp), logging.getLogger("test.pv"))
            with self.assertRaises(TrpError):
                mod._resolve_media_path(ctx_bad)

            fake_proc = mock.Mock(returncode=0)
            with (
                mock.patch.object(mod, "_find_vlc_executable", return_value=Path(r"C:\VLC\vlc.exe")),
                mock.patch.object(mod.subprocess, "run", return_value=fake_proc) as run_mock,
            ):
                rc = mod.run(ctx)
            self.assertEqual(rc, 0)
            run_mock.assert_called_once_with([r"C:\VLC\vlc.exe", r"E:\Videos\Demo.mkv", "--fullscreen"], check=False)


class InjectableUiAndCliTests(unittest.TestCase):
    def test_in_process_cli_with_injectable_ui(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            tasks_dir = base / "tasks"
            tasks_dir.mkdir()
            shutil.copy2(TASKS_DIR / "task.example.py", tasks_dir / "task.example.py")

            out, err = io.StringIO(), io.StringIO()
            ui = ConsoleUI(out=out, err=err)

            self.assertEqual(cli_main(["help"], base_dir=base, app_path=base / "trp.pyzw", ui=ui), 0)
            self.assertEqual(cli_main(["info"], base_dir=base, app_path=base / "trp.pyzw", ui=ui), 0)
            self.assertEqual(
                cli_main(["trp://example?name=Steve&verbose&tag=py&tag=idiomatic"], base_dir=base, app_path=base / "trp.pyzw", ui=ui),
                0,
            )
            self.assertEqual(cli_main(["trp://../evil"], base_dir=base, app_path=base / "trp.pyzw", ui=ui), 1)

            stdout_text = out.getvalue()
            self.assertIn("statisch via ast", stdout_text)
            self.assertIn("Values['tag'] = ('py', 'idiomatic')", stdout_text)
            self.assertIn("Hallo, Steve!", stdout_text)
            self.assertIn("Path Traversal", err.getvalue())

    def test_registration_and_messagebox_ui(self) -> None:
        self.assertEqual(
            format_execution_command(r"C:\TRP\trp.pyzw", r"C:\Python\pythonw.exe"),
            r'"C:\Python\pythonw.exe" "C:\TRP\trp.pyzw" "%1"',
        )
        self.assertIsInstance(get_registration_status(), RegistrationStatus)
        resolved = resolve_pythonw_executable(sys.executable)
        if Path(sys.executable).resolve().with_name("pythonw.exe").is_file():
            self.assertEqual(resolved.name.lower(), "pythonw.exe")

        box_ui = MessageBoxUI()
        with mock.patch.object(box_ui, "_show") as show_mock:
            box_ui.info("T", "M")
            box_ui.error("T", "E")
        self.assertEqual(show_mock.call_count, 2)

    def test_isolated_zipapp_and_optional_dist(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            tmp_root = Path(tmp)
            stage = tmp_root / "stage"
            stage_pkg = stage / "trp"
            stage_pkg.mkdir(parents=True)
            for py_file in (SRC_DIR / "trp").glob("*.py"):
                shutil.copy2(py_file, stage_pkg / py_file.name)

            sim_dist = tmp_root / "sim"
            (sim_dist / "tasks").mkdir(parents=True)
            pyzw_path = sim_dist / "trp.pyzw"
            zipapp.create_archive(stage, target=pyzw_path, main="trp.cli:main", compressed=True)
            shutil.copy2(TASKS_DIR / "task.example.py", sim_dist / "tasks" / "task.example.py")

            proc = subprocess.run(
                [sys.executable, str(pyzw_path), "trp://example?name=Iso&verbose&tag=a&tag=b"],
                cwd=Path(tempfile.gettempdir()),
                env={**os.environ, "TRP_NO_GUI": "1"},
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(proc.returncode, 0, msg=proc.stderr)
            self.assertIn("Values['tag'] = ('a', 'b')", proc.stdout)
            self.assertIn("Hallo, Iso!", proc.stdout)

        self.assertEqual(resolve_host_paths(base_dir_override=PY_IDIOMATIC_DIR)[1], PY_IDIOMATIC_DIR.resolve())

    @unittest.skipUnless((DIST_DIR / "trp.pyzw").is_file() and (DIST_DIR / "trp.ps1").is_file(), "dist nicht gebaut")
    def test_built_dist(self) -> None:
        env = {**os.environ, "TRP_NO_GUI": "1"}
        cwd = Path(tempfile.gettempdir())
        ps_proc = subprocess.run(
            [
                "powershell",
                "-NoProfile",
                "-ExecutionPolicy",
                "Bypass",
                "-File",
                str(DIST_DIR / "trp.ps1"),
                "trp://example?name=Steve&verbose&tag=py&tag=idiomatic",
            ],
            cwd=cwd,
            env=env,
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertEqual(ps_proc.returncode, 0, msg=ps_proc.stderr)
        self.assertIn("Hallo, Steve!", ps_proc.stdout)


if __name__ == "__main__":
    unittest.main(verbosity=2)
