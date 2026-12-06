"""Automatisierte Tests für den Python-TRP-Prototyp (ohne Registry-Schreibzugriffe)."""

from __future__ import annotations

import importlib.util
import io
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
import zipapp
from pathlib import Path
from unittest import mock

PYTHON_EXPERIMENT_DIR = Path(__file__).resolve().parent.parent
SRC_DIR = PYTHON_EXPERIMENT_DIR / "src"
TASKS_DIR = PYTHON_EXPERIMENT_DIR / "tasks"
DIST_DIR = PYTHON_EXPERIMENT_DIR / "dist"

if str(SRC_DIR) not in sys.path:
    sys.path.insert(0, str(SRC_DIR))

from trp.cli import main as cli_main  # noqa: E402
from trp.cli import resolve_host_paths  # noqa: E402
from trp.contracts import TaskContext, TaskResult  # noqa: E402
from trp.plugins import discover_tasks, execute_task, resolve_plugin_path  # noqa: E402
from trp.protocol import is_valid_task_name, normalize_task_name, parse_url  # noqa: E402
from trp.registration import (  # noqa: E402
    RegistrationStatus,
    format_execution_command,
    get_registration_status,
    resolve_pythonw_executable,
)
from trp.ui import NativeUi  # noqa: E402


class TrpUrlParserTests(unittest.TestCase):
    def test_valid_url_with_encoded_filepath_and_flag(self) -> None:
        url, err = parse_url(
            "TRP://play-video/?filepath=D%3A%5CVideos%5CMein+Film.mp4&fullscreen&Verbose=TRUE"
        )
        self.assertIsNone(err)
        self.assertIsNotNone(url)
        assert url is not None
        self.assertEqual(url.protocol, "trp")
        self.assertEqual(url.task_name, "play_video")
        self.assertEqual(url.arguments["filepath"], r"D:\Videos\Mein Film.mp4")
        self.assertEqual(url.arguments["fullscreen"], "")
        self.assertEqual(url.arguments["Verbose"], "TRUE")

    def test_nested_path_normalization_and_short_scheme(self) -> None:
        url, err = parse_url("trp:media/play-video?id=42")
        self.assertIsNone(err)
        assert url is not None
        self.assertEqual(url.task_name, "media.play_video")
        self.assertEqual(url.arguments["id"], "42")

    def test_duplicate_case_insensitive_argument_keeps_latest_value(self) -> None:
        url, err = parse_url("trp://example?Name=Erste&&name=Zweite")
        self.assertIsNone(err)
        assert url is not None
        ctx = TaskContext("trp", url.task_name, url.raw_task_path, url.raw_url, url.arguments, ".", lambda _: None)
        self.assertEqual(ctx.get_arg("NAME"), "Zweite")
        self.assertEqual(len(url.arguments), 1)

    def test_invalid_urls_and_path_traversal_are_rejected(self) -> None:
        invalid_cases = [
            "",
            "   ",
            "nur_text_ohne_doppelpunkt",
            "http://example",
            "trp://",
            "trp:///",
            "trp://../evil",
            r"trp://foo\bar",
            "trp://bad$task",
            "trp://example?name=%2",
            "trp://example?name=%ZZ",
            "trp://example?name=%FF%FE",
        ]
        for raw in invalid_cases:
            with self.subTest(raw=raw):
                url, err = parse_url(raw)
                self.assertIsNone(url)
                self.assertIsNotNone(err)

    def test_normalize_helpers(self) -> None:
        self.assertTrue(is_valid_task_name("alpha.beta_1"))
        self.assertFalse(is_valid_task_name("alpha..beta"))
        self.assertFalse(is_valid_task_name(""))
        name, err = normalize_task_name("tools/my-task/")
        self.assertIsNone(err)
        self.assertEqual(name, "tools.my_task")


class ContractsTests(unittest.TestCase):
    def test_task_context_args_and_bools(self) -> None:
        ctx = TaskContext(
            protocol="trp",
            task_name="demo",
            raw_task_path="demo",
            raw_url="trp://demo?Flag&One=1&Yes=yes&TrueVal=True&No=false&Zero=0",
            arguments={
                "Flag": "",
                "One": "1",
                "Yes": "yes",
                "TrueVal": "True",
                "No": "false",
                "Zero": "0",
            },
            host_directory=r"C:\Temp",
            log=lambda _: None,
        )
        self.assertTrue(ctx.get_bool_arg("flag"))
        self.assertTrue(ctx.get_bool_arg("one"))
        self.assertTrue(ctx.get_bool_arg("yes"))
        self.assertTrue(ctx.get_bool_arg("trueval"))
        self.assertFalse(ctx.get_bool_arg("no"))
        self.assertFalse(ctx.get_bool_arg("zero"))
        self.assertFalse(ctx.get_bool_arg("missing"))
        self.assertEqual(ctx.get_arg("missing", "fallback"), "fallback")

        with self.assertRaises(ValueError):
            ctx.get_arg("   ")

    def test_task_result_factories(self) -> None:
        ok = TaskResult.ok("alles gut")
        self.assertEqual(ok.status, 0)
        self.assertEqual(ok.message, "alles gut")

        fail_zero = TaskResult.fail(0, "fehler")
        self.assertEqual(fail_zero.status, 1)
        self.assertEqual(fail_zero.message, "fehler")


class TaskLoaderTests(unittest.TestCase):
    def test_search_path_priority_and_execution_styles(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            tasks_dir = base / "tasks"
            sub_dir = tasks_dir / "alpha"
            sub_dir.mkdir(parents=True)

            # Alle 3 Stufen anlegen: Root muss gewinnen
            (sub_dir / "task.alpha.py").write_text(
                "def run(ctx):\n    return 10\n",
                encoding="utf-8",
            )
            (tasks_dir / "task.alpha.py").write_text(
                "def run(ctx):\n    return 20\n",
                encoding="utf-8",
            )
            (base / "task.alpha.py").write_text(
                "def run(ctx):\n    return 30\n",
                encoding="utf-8",
            )

            resolved = resolve_plugin_path(base, "alpha")
            self.assertEqual(resolved, (base / "task.alpha.py").resolve())

            url, _ = parse_url("trp://alpha")
            assert url is not None
            result = execute_task(url, base, lambda _: None)
            self.assertEqual(result.status, 30)

            # Root entfernen -> tasks/task.alpha.py gewinnt
            (base / "task.alpha.py").unlink()
            self.assertEqual(resolve_plugin_path(base, "alpha"), (tasks_dir / "task.alpha.py").resolve())
            result2 = execute_task(url, base, lambda _: None)
            self.assertEqual(result2.status, 20)

            # Auch in tasks/ entfernen -> tasks/alpha/task.alpha.py gewinnt
            (tasks_dir / "task.alpha.py").unlink()
            self.assertEqual(resolve_plugin_path(base, "alpha"), (sub_dir / "task.alpha.py").resolve())
            result3 = execute_task(url, base, lambda _: None)
            self.assertEqual(result3.status, 10)

    def test_dataclass_subfolder_helper_and_no_pycache(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            sub_dir = base / "tasks" / "dc_helper"
            sub_dir.mkdir(parents=True)

            (sub_dir / "my_local_helper_xyz.py").write_text(
                "def greet(name: str) -> str:\n    return f'Hi {name}'\n",
                encoding="utf-8",
            )
            (sub_dir / "task.dc_helper.py").write_text(
                "\n".join(
                    [
                        "from dataclasses import dataclass",
                        "from trp import TaskContext, TaskResult, trp_task",
                        "import my_local_helper_xyz",
                        "",
                        "@dataclass",
                        "class Payload:",
                        "    who: str",
                        "",
                        '@trp_task("dc_helper", description="Dataclass + Helper")',
                        "def run(ctx: TaskContext) -> TaskResult:",
                        "    p = Payload(ctx.get_arg('who', 'Gast') or 'Gast')",
                        "    ctx.log('helper log')",
                        "    return TaskResult.ok(my_local_helper_xyz.greet(p.who))",
                    ]
                ),
                encoding="utf-8",
            )

            logs: list[str] = []
            url, _ = parse_url("trp://dc-helper?who=Python314")
            assert url is not None
            result = execute_task(url, base, logs.append)
            self.assertEqual(result.status, 0)
            self.assertEqual(result.message, "Hi Python314")
            self.assertEqual(logs, ["helper log"])
            self.assertFalse((sub_dir / "__pycache__").exists())

    def test_awaitable_entry_uses_asyncio_run(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            tasks_dir = base / "tasks"
            tasks_dir.mkdir(parents=True)
            (tasks_dir / "task.async_demo.py").write_text(
                "\n".join(
                    [
                        "from trp import TaskContext, TaskResult",
                        "",
                        "async def run(ctx: TaskContext) -> TaskResult:",
                        "    return TaskResult.ok('async ok')",
                    ]
                ),
                encoding="utf-8",
            )

            def fake_asyncio_run(coro):
                coro.close()
                return TaskResult.ok("mocked async")

            url, _ = parse_url("trp://async_demo")
            assert url is not None
            with mock.patch("asyncio.run", side_effect=fake_asyncio_run) as run_mock:
                result = execute_task(url, base, lambda _: None)

            self.assertEqual(result.status, 0)
            self.assertEqual(result.message, "mocked async")
            run_mock.assert_called_once()

    def test_discover_reports_broken_plugin_without_aborting(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            tasks_dir = base / "tasks"
            tasks_dir.mkdir(parents=True)

            shutil.copy2(TASKS_DIR / "task.example.py", tasks_dir / "task.example.py")
            (tasks_dir / "task.broken.py").write_text("def broken(:\n    pass\n", encoding="utf-8")

            descriptors = discover_tasks(base)
            by_name = {d.task_name: d for d in descriptors}

            self.assertIn("example", by_name)
            self.assertIsNone(by_name["example"].load_error)
            self.assertIn("Beispiel-Plugin", by_name["example"].description or "")

            self.assertIn("broken", by_name)
            self.assertIsNotNone(by_name["broken"].load_error)
            self.assertFalse((tasks_dir / "__pycache__").exists())

    def test_missing_task_and_exception_handling(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            (base / "tasks").mkdir()
            (base / "tasks" / "task.crash.py").write_text(
                "def run(ctx):\n    raise RuntimeError('Boom!')\n",
                encoding="utf-8",
            )

            missing_url, _ = parse_url("trp://does_not_exist")
            assert missing_url is not None
            missing_res = execute_task(missing_url, base, lambda _: None)
            self.assertEqual(missing_res.status, 1)
            self.assertIn("nicht gefunden", missing_res.message or "")

            crash_url, _ = parse_url("trp://crash")
            assert crash_url is not None
            crash_res = execute_task(crash_url, base, lambda _: None)
            self.assertEqual(crash_res.status, 1)
            self.assertIn("Boom!", crash_res.message or "")


class PlayVideoTaskTests(unittest.TestCase):
    @staticmethod
    def _load_play_video_module():
        plugin_path = TASKS_DIR / "task.play_video.py"
        spec = importlib.util.spec_from_file_location("_test_play_video", plugin_path)
        assert spec is not None and spec.loader is not None
        module = importlib.util.module_from_spec(spec)
        sys.modules["_test_play_video"] = module
        spec.loader.exec_module(module)
        return module

    def tearDown(self) -> None:
        sys.modules.pop("_test_play_video", None)

    def test_resolve_media_path_filepath_and_meta_json(self) -> None:
        mod = self._load_play_video_module()

        with tempfile.TemporaryDirectory() as tmp:
            meta_file = Path(tmp) / "meta.json"
            meta_file.write_text(
                json.dumps({"42": {"file": r"E:\Videos\Filme\Demo.mkv"}, "bad": {}}),
                encoding="utf-8",
            )

            ctx_direct = TaskContext(
                "trp", "play_video", "play_video", "trp://play_video?filepath=C%3A%5Cx.mp4",
                {"filepath": r"C:\x.mp4"}, tmp, lambda _: None,
            )
            self.assertEqual(mod._resolve_media_path(ctx_direct), (r"C:\x.mp4", None))

            ctx_meta = TaskContext(
                "trp", "play_video", "play_video", "trp://play_video",
                {"type": "movie", "id": "42", "meta": str(meta_file)}, tmp, lambda _: None,
            )
            self.assertEqual(mod._resolve_media_path(ctx_meta), (r"E:\Videos\Filme\Demo.mkv", None))

            ctx_missing_id = TaskContext(
                "trp", "play_video", "play_video", "trp://play_video",
                {"type": "movie", "id": "99", "meta": str(meta_file)}, tmp, lambda _: None,
            )
            media, err = mod._resolve_media_path(ctx_missing_id)
            self.assertIsNone(media)
            self.assertIn("99", err or "")

            ctx_bad_entry = TaskContext(
                "trp", "play_video", "play_video", "trp://play_video",
                {"type": "movie", "id": "bad", "meta": str(meta_file)}, tmp, lambda _: None,
            )
            media2, err2 = mod._resolve_media_path(ctx_bad_entry)
            self.assertIsNone(media2)
            self.assertIn("file", err2 or "")

    def test_run_invokes_vlc_with_expected_arguments(self) -> None:
        mod = self._load_play_video_module()
        logs: list[str] = []
        ctx = TaskContext(
            "trp",
            "play_video",
            "play_video",
            "trp://play_video?filepath=C%3A%5CMedia%5CVid.mkv&fullscreen=1",
            {"filepath": r"C:\Media\Vid.mkv", "fullscreen": "1"},
            ".",
            logs.append,
        )

        fake_proc = mock.Mock(returncode=0)
        with (
            mock.patch.object(mod, "_find_vlc_executable", return_value=Path(r"C:\VLC\vlc.exe")),
            mock.patch.object(mod.subprocess, "run", return_value=fake_proc) as run_mock,
        ):
            result = mod.run(ctx)

        self.assertEqual(result.status, 0)
        run_mock.assert_called_once_with([r"C:\VLC\vlc.exe", r"C:\Media\Vid.mkv", "--fullscreen"], check=False)
        self.assertTrue(any("--fullscreen" in entry for entry in logs))


class RegistrationAndUiTests(unittest.TestCase):
    def test_format_execution_command_and_pythonw_resolution(self) -> None:
        cmd = format_execution_command(r"C:\Tools\trp.pyzw", r"C:\Python314\pythonw.exe")
        self.assertEqual(cmd, r'"C:\Python314\pythonw.exe" "C:\Tools\trp.pyzw" "%1"')

        with self.assertRaises(ValueError):
            format_execution_command("  ", r"C:\Python314\pythonw.exe")

        resolved_pythonw = resolve_pythonw_executable(sys.executable)
        expected_sibling = Path(sys.executable).resolve().with_name("pythonw.exe")
        if expected_sibling.is_file():
            self.assertEqual(resolved_pythonw, expected_sibling)

    def test_read_only_registration_status(self) -> None:
        status = get_registration_status()
        self.assertIsInstance(status, RegistrationStatus)

    def test_native_ui_falls_back_to_messagebox_without_stdout(self) -> None:
        prev_stdout = sys.stdout
        prev_init = NativeUi._initialized
        prev_has_console = NativeUi._has_console
        try:
            sys.stdout = None  # type: ignore[assignment]
            NativeUi.initialize()
            self.assertFalse(NativeUi.has_console())

            with mock.patch.object(NativeUi, "_show_message_box") as box_mock:
                NativeUi.show_info("Titel", "Info-Text")
                NativeUi.show_error("Fehler", "Fehler-Text")

            self.assertEqual(box_mock.call_count, 2)
        finally:
            sys.stdout = prev_stdout
            NativeUi._initialized = prev_init
            NativeUi._has_console = prev_has_console


class CliAndZipappEndToEndTests(unittest.TestCase):
    def test_cli_in_process_info_help_and_example(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            tasks_dir = base / "tasks"
            tasks_dir.mkdir()
            shutil.copy2(TASKS_DIR / "task.example.py", tasks_dir / "task.example.py")

            fake_out = io.StringIO()
            fake_err = io.StringIO()
            with mock.patch("sys.stdout", fake_out), mock.patch("sys.stderr", fake_err):
                NativeUi.initialize()
                exit_help = cli_main(["help"], base_dir=base, app_path=base / "trp.pyzw")
                exit_info = cli_main(["info"], base_dir=base, app_path=base / "trp.pyzw")
                exit_example = cli_main(
                    ["trp://example?name=Steve&verbose"],
                    base_dir=base,
                    app_path=base / "trp.pyzw",
                )
                exit_bad = cli_main(["trp://../bad"], base_dir=base, app_path=base / "trp.pyzw")

            self.assertEqual(exit_help, 0)
            self.assertEqual(exit_info, 0)
            self.assertEqual(exit_example, 0)
            self.assertEqual(exit_bad, 1)

            stdout_text = fake_out.getvalue()
            self.assertIn("Verwendung:", stdout_text)
            self.assertIn("Gefundene Tasks (1):", stdout_text)
            self.assertIn("[example] Arg 'name' = 'Steve'", stdout_text)
            self.assertIn("Hallo, Steve!", stdout_text)
            self.assertIn("Path Traversal", fake_err.getvalue())

    def test_isolated_zipapp_build_and_execution_from_other_cwd(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            tmp_root = Path(tmp)
            stage = tmp_root / "stage"
            stage_pkg = stage / "trp"
            stage_pkg.mkdir(parents=True)
            for py_file in (SRC_DIR / "trp").glob("*.py"):
                shutil.copy2(py_file, stage_pkg / py_file.name)

            dist_sim = tmp_root / "sim_install"
            (dist_sim / "tasks").mkdir(parents=True)
            pyzw_path = dist_sim / "trp.pyzw"
            zipapp.create_archive(stage, target=pyzw_path, main="trp.cli:main", compressed=True)
            shutil.copy2(TASKS_DIR / "task.example.py", dist_sim / "tasks" / "task.example.py")
            shutil.copy2(PYTHON_EXPERIMENT_DIR / "launcher" / "trp.cmd", dist_sim / "trp.cmd")
            shutil.copy2(PYTHON_EXPERIMENT_DIR / "launcher" / "trp.ps1", dist_sim / "trp.ps1")

            other_cwd = Path(tempfile.gettempdir())

            env = os.environ.copy()
            env["TRP_NO_GUI"] = "1"

            info_proc = subprocess.run(
                [sys.executable, str(pyzw_path), "info"],
                cwd=other_cwd,
                env=env,
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(info_proc.returncode, 0, msg=info_proc.stderr)
            self.assertIn(str(pyzw_path.resolve()), info_proc.stdout)
            self.assertIn("example", info_proc.stdout)

            pyzw_proc = subprocess.run(
                [sys.executable, str(pyzw_path), "trp://example?name=ZipApp&verbose"],
                cwd=other_cwd,
                env=env,
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(pyzw_proc.returncode, 0, msg=pyzw_proc.stderr)
            self.assertIn("Hallo, ZipApp!", pyzw_proc.stdout)
            self.assertIn("[example] Arg 'name' = 'ZipApp'", pyzw_proc.stdout)

            cmd_proc = subprocess.run(
                f'cmd.exe /d /s /c ""{dist_sim / "trp.cmd"}" "trp://example?name=CmdZip&verbose""',
                cwd=other_cwd,
                env={**env, "TRP_PYTHON": sys.executable},
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(cmd_proc.returncode, 0, msg=cmd_proc.stderr)
            self.assertIn("Hallo, CmdZip!", cmd_proc.stdout)
            self.assertIn("[example] Arg 'name' = 'CmdZip'", cmd_proc.stdout)

    def test_resolve_host_paths_explicit_override(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp).resolve()
            app, resolved_base = resolve_host_paths(base_dir_override=base)
            self.assertEqual(resolved_base, base)
            self.assertEqual(app, base / "trp.pyzw")

    @unittest.skipUnless(
        (DIST_DIR / "trp.pyzw").is_file()
        and (DIST_DIR / "trp.cmd").is_file()
        and (DIST_DIR / "trp.ps1").is_file(),
        "dist nicht gebaut",
    )
    def test_built_dist_artifacts(self) -> None:
        other_cwd = Path(tempfile.gettempdir())
        env = os.environ.copy()
        env["TRP_NO_GUI"] = "1"

        info_proc = subprocess.run(
            [str(DIST_DIR / "trp.cmd"), "info"],
            cwd=other_cwd,
            env=env,
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertEqual(info_proc.returncode, 0, msg=info_proc.stderr)
        self.assertIn("play_video", info_proc.stdout)
        self.assertIn("example", info_proc.stdout)

        ps_proc = subprocess.run(
            [
                "powershell",
                "-NoProfile",
                "-ExecutionPolicy",
                "Bypass",
                "-File",
                str(DIST_DIR / "trp.ps1"),
                "trp://example?name=PsTest&verbose",
            ],
            cwd=other_cwd,
            env=env,
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertEqual(ps_proc.returncode, 0, msg=ps_proc.stderr)
        self.assertIn("Hallo, PsTest!", ps_proc.stdout)
        self.assertIn("[example] Arg 'name' = 'PsTest'", ps_proc.stdout)

        cmd_proc = subprocess.run(
            f'cmd.exe /d /s /c ""{DIST_DIR / "trp.cmd"}" "trp://example?name=CmdTest&verbose""',
            cwd=other_cwd,
            env=env,
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertEqual(cmd_proc.returncode, 0, msg=cmd_proc.stderr)
        self.assertIn("Hallo, CmdTest!", cmd_proc.stdout)
        self.assertIn("[example] Arg 'name' = 'CmdTest'", cmd_proc.stdout)


if __name__ == "__main__":
    unittest.main(verbosity=2)
