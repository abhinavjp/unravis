"""BL-1176: the trust decision of docs/ops/SALT-TRUST-MODEL.md section 11 (method B) and the path rule."""
import datetime
import hashlib
import os
from pathlib import Path
import shutil
import sys
import types

import pytest

from test_unravis import ADMIN_SDDL, EMPTY_SHA, MODULE, NOW, WINDOW, _log, _policy, reader  # noqa: F401

SHA = "a" * 64


def _refused(result, word):
    assert result["ok"] is False, result
    assert result["error"]["code"] == "binary_untrusted", result
    assert result["reasons"] == [word], result


def _set(reader, **changes):
    reader.mod.__pillar__ = {"unravis_trust": _policy(**changes)}


def _entry(**changes):
    return dict(_policy()["entries"][0], **changes)


def test_health_and_version_report_the_applied_policy(reader):
    result = reader.mod.health()
    assert result["ok"], result
    trust = result["trust"]
    assert (trust["method"], trust["generation"], trust["entrySeq"], trust["keyId"]) == ("B", 3, 10, "rc-1")
    assert len(trust["policySha256"]) == 64
    assert trust["moduleSha256"] == hashlib.sha256(MODULE.read_bytes()).hexdigest()
    assert trust["clockStateSince"] == NOW.isoformat()
    assert reader.mod.version()["trust"]["policySha256"] == trust["policySha256"]
    assert _log(reader)[-1]["method"] == "B" and _log(reader)[-1]["seq"] == 10
    assert reader.calls and "trust" not in reader.mod.coverage(**WINDOW)


@pytest.mark.parametrize("pillar", [
    {}, {"unravis_trust": None}, {"unravis_trust": {}}, {"unravis_trust": []}, {"unravis_trust": "x"},
])
def test_missing_or_empty_pillar_refuses(reader, pillar):
    reader.mod.__pillar__ = pillar
    _refused(reader.mod.version(), "trust_unconfigured")
    assert reader.calls == []


@pytest.mark.parametrize("changes", [
    {"schema": 2}, {"schema": True}, {"generation": 0}, {"generation": "3"}, {"max_age": 0}, {"max_age": None},
    {"max_age": 61 * 86400}, {"channel": "beta"}, {"exec_floor": {}}, {"exec_floor": {"stable": 1}},
    {"exec_floor": {"rc": -1}}, {"blocked_sha256": "x"}, {"blocked_sha256": [""]}, {"entries": []},
    {"entries": [{}]}, {"issuedAt": ""}, {"expiresAt": 5}, {"allow_unsigned_until": "soon"}, {"extra": 1},
    {"ca_pins": []}, {"manifestSha256": "x"},
])
def test_a_malformed_policy_refuses_the_whole_list(reader, changes):
    _set(reader, **changes)
    _refused(reader.mod.version(), "trust_unconfigured")
    assert reader.calls == []


@pytest.mark.parametrize("entry", [
    {"sha256": ""}, {"sha256": "A" * 64}, {"execSeq": True}, {"role": "admin"}, {"signature_status": "?"},
    {"channel": ""}, {"version": ""}, {"keyId": ""}, {"extra": 1},
])
def test_one_malformed_entry_refuses_the_whole_list(reader, entry):
    _set(reader, entries=[_entry(), _entry(sha256=SHA, **{k: v for k, v in entry.items() if k != "sha256"})
                          if "sha256" not in entry else _entry(**entry)])
    _refused(reader.mod.version(), "trust_unconfigured")


def test_a_missing_field_or_a_duplicate_entry_refuses(reader):
    for key in ("max_age", "syncedAt", "allow_unsigned_until", "blocked_sha256", "exec_floor"):
        policy = _policy()
        del policy[key]
        reader.mod.__pillar__ = {"unravis_trust": policy}
        _refused(reader.mod.version(), "trust_unconfigured")
    _set(reader, entries=[_entry(), _entry()])
    _refused(reader.mod.version(), "trust_unconfigured")


@pytest.mark.parametrize(("changes", "word"), [
    ({"expiresAt": "2026-12-06T11:00:00Z"}, "policy_expired"),
    ({"expiresAt": "2027-03-01T00:00:00Z"}, "policy_expired"),
    ({"issuedAt": "2026-12-06T12:30:00Z"}, "policy_expired"),
    ({"syncedAt": "2026-11-01T00:00:00Z"}, "trust_stale"),
    ({"syncedAt": "2026-12-06T12:30:00Z"}, "trust_clock"),
    ({"blocked_sha256": [EMPTY_SHA]}, "blocked"),
    ({"exec_floor": {"rc": 11}}, "rollback"),
    ({"channel": "stable", "exec_floor": {"stable": 0}}, "channel_mismatch"),
    ({"allow_unsigned_until": "2026-12-05T00:00:00Z"}, "unsigned_after_cutoff"),
])
def test_policy_refusals(reader, changes, word):
    _set(reader, **changes)
    _refused(reader.mod.version(), word)
    assert reader.calls == []
    assert _log(reader)[-1]["result"] == "binary_untrusted"
    _refused(reader.mod.health(), word)


@pytest.mark.parametrize("entry", [{"sha256": SHA}, {"role": "installer"}, {"role": "app_zip"}])
def test_only_a_reader_entry_with_this_hash_authorizes(reader, entry):
    _set(reader, entries=[_entry(**entry)])
    _refused(reader.mod.version(), "hash_not_authorized")
    reader.binary.write_bytes(b"replaced")
    _set(reader)
    _refused(reader.mod.version(), "hash_not_authorized")
    assert reader.calls == []


@pytest.mark.parametrize(("state", "listed", "word"), [
    ("signed", "signed", "signed_method_a_unconfigured"),  # an authorised hash never rescues a signed file
    ("signed", "unsigned", "policy_mismatch"),
    ("unsigned", "signed", "policy_mismatch"),
    ("invalid", "unsigned", "bad_signature"),
    ("invalid", "signed", "bad_signature"),
])
def test_a_signed_or_broken_signature_never_falls_back_to_the_hash(reader, monkeypatch, state, listed, word):
    monkeypatch.setattr(reader.mod, "_signature_state", lambda path, file, handle: state)
    _set(reader, entries=[_entry(signature_status=listed)])
    _refused(reader.mod.version(), word)
    assert reader.calls == []


@pytest.mark.parametrize("key", ["signer_thumbprints", "unravis_trust", "ca_pins", "allow_unsigned_until", "max_age"])
def test_trust_data_in_the_minion_config_is_refused(reader, key):
    reader.config[key] = []
    _refused(reader.mod.version(), "config_in_wrong_place")
    assert reader.calls == []


@pytest.mark.parametrize("dunder", ["__opts__", "__grains__"])
def test_trust_data_in_opts_or_grains_is_refused(reader, dunder):
    getattr(reader.mod, dunder)["unravis_trust"] = _policy()
    _refused(reader.mod.version(), "config_in_wrong_place")


def test_the_policy_is_copied_once_per_call(reader, monkeypatch):
    def state(path, file, handle):
        reader.mod.__pillar__["unravis_trust"]["blocked_sha256"].append(EMPTY_SHA)
        return "unsigned"

    monkeypatch.setattr(reader.mod, "_signature_state", state)
    assert reader.mod.version()["ok"]


def test_an_unsigned_build_gets_only_the_keeper_free_verbs(reader, monkeypatch):
    monkeypatch.setattr(reader.mod, "_UNSIGNED_VERBS", ("version", "health", "coverage", "blackbox"))
    reader.config["allow_live"] = True
    calls = [lambda: reader.mod.audit("s", **WINDOW), lambda: reader.mod.case("list"),
             lambda: reader.mod.live("s", "stats", **WINDOW), reader.mod.logs_list,
             lambda: reader.mod.logs_tail("app"), lambda: reader.mod.logs_search("app", "text"),
             reader.mod.diag_status, reader.mod.diag_bundle]
    for call in calls:
        _refused(call(), "keeper_needs_signature")
    assert reader.calls == []
    for call in (reader.mod.version, reader.mod.health, lambda: reader.mod.coverage(**WINDOW),
                 lambda: reader.mod.blackbox(**WINDOW)):
        assert call()["ok"]


def test_the_real_verb_list_is_the_models():
    source = MODULE.read_text(encoding="utf-8")
    assert '_UNSIGNED_VERBS = ("version", "health", "coverage", "blackbox")' in source


def test_a_clock_that_went_back_refuses_and_a_tampered_state_refuses(reader, monkeypatch):
    assert reader.mod.health()["ok"]
    monkeypatch.setattr(reader.mod, "_now", lambda: NOW - datetime.timedelta(minutes=9))
    assert reader.mod.health()["ok"]
    monkeypatch.setattr(reader.mod, "_now", lambda: NOW - datetime.timedelta(hours=1))
    _set(reader, syncedAt="2026-12-06T09:00:00Z")
    _refused(reader.mod.health(), "trust_clock")
    state = reader.log.parent / "clock.state"
    assert state.read_bytes().startswith(NOW.isoformat().encode())  # never lowered
    monkeypatch.setattr(reader.mod, "_now", lambda: NOW)
    state.write_bytes(b"2020-01-01T00:00:00+00:00|00")
    _refused(reader.mod.health(), "trust_clock")


@pytest.mark.parametrize("name", ["clock.state", "run-" + "0" * 32])
def test_module_state_names_cannot_be_the_audit_log(reader, name):
    reader.config["log_path"] = str(reader.log.with_name(name))
    assert reader.mod.version()["error"]["code"] == "audit_unavailable"


def test_left_over_run_folders_are_removed(reader):
    reader.log.parent.mkdir(mode=0o700)
    stale = reader.log.parent / ("run-" + "1" * 32)
    stale.mkdir()
    (stale / "junk").write_bytes(b"x")
    assert reader.mod.version()["ok"]
    assert not [path for path in reader.log.parent.iterdir() if path.name.startswith("run-")]


TI = "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"


@pytest.mark.parametrize(("sddl", "strict", "ancestor"), [
    (ADMIN_SDDL, True, True),
    # Default Program Files: TrustedInstaller owns it; CREATOR OWNER is inherit-only; users read and execute.
    (f"O:{TI}D:PAI(A;;FA;;;{TI})(A;CIIO;GA;;;{TI})(A;;0x1301bf;;;SY)(A;OICIIO;GA;;;SY)(A;;0x1200a9;;;BU)"
     "(A;OICIIO;GXGR;;;BU)(A;OICIIO;GA;;;CO)(A;;0x1200a9;;;AC)", True, True),
    # Default C:\: authenticated users may create folders, and hold an inherit-only modify.
    (f"O:{TI}D:PAI(A;OICIIO;SDGXGWGR;;;AU)(A;;LC;;;AU)(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)(A;OICI;0x1200a9;;;BU)",
     False, True),
    # Default C:\ProgramData: users may create files and folders.
    ("O:SYD:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICIIO;GA;;;CO)(A;OICI;0x1200a9;;;BU)(A;CI;DCLCRPCR;;;BU)",
     False, True),
    ("O:BAD:(A;;FA;;;BA)(A;;0x2;;;BU)", False, True),
    ("O:BAD:(A;;FA;;;BA)(A;;0x4;;;BU)", False, True),
    ("O:BAD:(A;;FA;;;BA)(A;;0x40;;;BU)", False, False),
    ("O:BAD:(A;;FA;;;BA)(A;;SD;;;BU)", False, False),
    ("O:BAD:(A;;FA;;;BA)(A;;WD;;;AU)", False, False),
    ("O:BAD:(A;;FA;;;BA)(A;;WO;;;WD)", False, False),
    ("O:BAD:(A;;GA;;;BU)", False, False),
    ("O:BAD:(A;;0x2000000;;;BU)", False, False),
    ("O:BAD:(A;;GW;;;BU)", False, True),
    ("O:BAD:(A;;FA;;;BA)(D;;FA;;;BU)(A;;FA;;;BU)", False, False),
    ("O:BUD:(A;;FA;;;BA)", False, False),
    ("O:OWD:(A;;FA;;;BA)", False, False),
    ("O:BAD:(A;;FA;;;OW)", True, True),
    ("O:BA", False, False),
    ("O:BAD:NO_ACCESS_CONTROL", False, False),
    ("O:BAD:(XA;;FA;;;BA)", False, False),
    ("O:BAD:(OA;;FA;bf967aba-0de6-11d0-a285-00aa003049e2;;BA)", False, False),
    ("O:BAD:(A;;ZZ;;;BU)", False, False),
])
def test_the_path_rule_per_ace(reader, sddl, strict, ancestor):
    assert reader.mod._acl_ok(sddl, True) is strict
    assert reader.mod._acl_ok(sddl, False) is ancestor


@pytest.mark.parametrize(("bad", "folder"), [(0, "unravis.exe"), (1, "bin"), (2, "Unravis"), (3, "Program Files")])
def test_the_install_chain_is_checked_folder_by_folder(reader, monkeypatch, bad, folder):
    root = reader.binary.parent / "Program Files"
    path = str(root / "Unravis" / "bin" / "unravis.exe")
    writable = "O:BAD:(A;;FA;;;BA)(A;;0x10000;;;BU)"
    monkeypatch.setattr(reader.mod, "_windows_dir_sddl",
                        lambda item: writable if os.path.basename(item) == folder else ADMIN_SDDL)
    assert reader.mod._install_acl_ok(path) is False
    monkeypatch.setattr(reader.mod, "_windows_dir_sddl", lambda item: ADMIN_SDDL)
    assert reader.mod._install_acl_ok(path) is True


# ---- real Windows: no mocks of the Win32 calls --------------------------------------------------------------------------------

windows = pytest.mark.skipif(os.name != "nt", reason="Windows APIs")


@pytest.fixture
def real(reader, monkeypatch):
    """The reader fixture with the real signature check, held handle, verb list and native launch. Only the folder
    rights stay faked: a test folder is owned by the test user, which the path rule rightly refuses. whoami.exe stands
    for an unsigned build: it has no embedded signature, so Windows answers TRUST_E_NOSIGNATURE."""
    import importlib.util

    spec = importlib.util.spec_from_file_location("unravis_real", MODULE)
    fresh = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(fresh)
    # The function is rebound to the patched module's globals, so its refusals are that module's _Refusal.
    monkeypatch.setattr(reader.mod, "_signature_state",
                        types.FunctionType(fresh._signature_state.__code__, reader.mod.__dict__))
    monkeypatch.setattr(reader.mod, "_popen", reader.mod._NativeProcess)
    monkeypatch.setattr(reader.mod, "_UNSIGNED_VERBS", fresh._UNSIGNED_VERBS)
    shutil.copyfile(Path(os.environ["SystemRoot"]) / "System32" / "whoami.exe", reader.binary)
    sha = hashlib.sha256(reader.binary.read_bytes()).hexdigest()
    reader.mod.__pillar__ = {"unravis_trust": _policy(sha)}
    reader.sha = sha
    return reader


@windows
def test_real_unsigned_exe_is_authorised_and_launched_natively(real):
    assert real.mod.health()["ok"], real.mod.health()
    real.config["include_reader_stderr"] = True
    result = real.mod.version()
    # whoami refuses the reader's arguments: the point is that it really started, ran to its end and was read.
    assert result["exit_code"] == 1 and result["error"]["code"] == "reader_failed", result
    assert result["untrusted_data"]["stderr_tail"]
    assert result["limits_applied"] == {"priority": True, "memory": True}


@windows
def test_real_native_launch_returns_output_larger_than_the_pipe(real, tmp_path):
    env = {"SystemRoot": os.environ["SystemRoot"], "PATH": os.path.join(os.environ["SystemRoot"], "System32")}
    exe = str(Path(os.environ["SystemRoot"]) / "System32" / "cmd.exe")
    process = real.mod._NativeProcess([exe, "/d", "/c", "for /l %i in (1,1,400) do @echo 0123456789012345"],
                                      env=env, cwd=str(tmp_path), creationflags=0x08000000)
    with _held(real.mod, exe) as held:
        process.verify_image(held)
        process.resume()
        data = b""
        while chunk := process.stdout.read(4096):
            data += chunk
        assert process.wait(timeout=20) == 0
    assert data.count(b"0123456789012345") == 400
    process.stdout.close()
    process.stderr.close()


def _held(mod, path):
    import contextlib

    @contextlib.contextmanager
    def hold():
        handle = mod._open_shared(path, 0x80000000, 1)
        try:
            yield handle
        finally:
            mod._kernel32().CloseHandle(handle)

    return hold()


@windows
def test_real_image_that_is_not_the_held_file_is_refused(real, tmp_path):
    system = Path(os.environ["SystemRoot"]) / "System32"
    process = real.mod._NativeProcess([str(system / "whoami.exe")], env={"SystemRoot": os.environ["SystemRoot"]},
                                      cwd=str(tmp_path), creationflags=0x08000000)
    try:
        with _held(real.mod, str(real.binary)) as held:
            with pytest.raises(real.mod._Refusal, match="file_changed"):
                process.verify_image(held)
    finally:
        process.kill()
        process.wait(timeout=10)
        process.stdout.close()
        process.stderr.close()


@windows
def test_real_held_file_cannot_be_changed_until_released(real):
    with real.mod._hold(str(real.binary)) as (file, handle):
        assert handle and real.mod._file_sha256(file) == real.sha
        for change in (lambda: real.binary.write_bytes(b"x"), real.binary.unlink,
                       lambda: real.binary.rename(real.binary.with_name("moved.exe"))):
            with pytest.raises(PermissionError):
                change()
    real.binary.write_bytes(b"x")


@windows
def test_real_tampered_hard_linked_or_streamed_files_are_refused(real):
    data = bytearray(real.binary.read_bytes())
    data[-1] ^= 1
    real.binary.write_bytes(bytes(data))
    _refused(real.mod.health(), "hash_not_authorized")
    data[-1] ^= 1
    real.binary.write_bytes(bytes(data))
    assert real.mod.health()["ok"]
    twin = real.binary.with_name("twin.exe")
    os.link(real.binary, twin)
    _refused(real.mod.health(), "path_unsafe")
    twin.unlink()
    with open(str(real.binary) + ":extra", "wb") as stream:
        stream.write(b"x")
    _refused(real.mod.health(), "path_unsafe")


@windows
def test_real_non_pe_and_embedded_signed_files_are_refused(real):
    real.binary.write_bytes(b"not a program")
    _set(real, sha=hashlib.sha256(b"not a program").hexdigest())
    _refused(real.mod.health(), "bad_signature")
    signed = Path(sys.base_prefix) / "python.exe"
    shutil.copyfile(signed, real.binary)
    with open(real.binary, "rb") as file:
        if not real.mod._pe_has_certificate(file):
            pytest.skip("This Python is not embedded-signed.")
    sha = hashlib.sha256(real.binary.read_bytes()).hexdigest()
    _set(real, sha=sha, entries=[_entry(sha256=sha, signature_status="signed")])
    _refused(real.mod.health(), "signed_method_a_unconfigured")
    data = bytearray(real.binary.read_bytes())
    data[4096] ^= 0xFF  # signed but broken: never method B
    real.binary.write_bytes(bytes(data))
    sha = hashlib.sha256(bytes(data)).hexdigest()
    _set(real, sha=sha)
    _refused(real.mod.health(), "bad_signature")


@windows
def test_real_folder_rights_of_this_windows():
    import importlib.util

    spec = importlib.util.spec_from_file_location("unravis_rights", MODULE)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    program_files = os.environ["ProgramFiles"]
    system_drive = os.environ["SystemDrive"] + "\\"
    assert mod._acl_ok(mod._windows_dir_sddl(program_files), True)
    assert mod._acl_ok(mod._windows_dir_sddl(system_drive), False)
    assert mod._acl_ok(mod._windows_dir_sddl(os.environ["ProgramData"]), False)
    assert mod._ancestors_ok(os.path.join(program_files, "Unravis"))
    assert not mod._acl_ok(mod._windows_dir_sddl(os.environ["TEMP"]), True)


@windows
def test_real_temp_folder_install_is_refused(real, monkeypatch):
    import importlib.util

    spec = importlib.util.spec_from_file_location("unravis_acl", MODULE)
    fresh = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(fresh)
    monkeypatch.setattr(real.mod, "_install_acl_ok",
                        lambda path: fresh._install_acl_ok(path))
    _refused(real.mod.health(), "path_unsafe")



@windows
def test_real_launch_of_a_different_file_is_refused_and_the_child_killed(real, monkeypatch):
    other = real.binary.with_name("other.exe")
    shutil.copyfile(real.binary, other)
    started = []

    class _Swapped(real.mod._NativeProcess):
        def __init__(self, argv, **options):
            super().__init__([str(other)] + argv[1:], **options)
            started.append(self)

    monkeypatch.setattr(real.mod, "_popen", _Swapped)
    _refused(real.mod.version(), "file_changed")
    assert started[0].wait(timeout=10) is not None
    assert _log(reader=real)[-1]["trust_reason"] == "file_changed"


@windows
def test_real_launch_without_a_job_object_is_not_resumed(real, monkeypatch):
    monkeypatch.setattr(real.mod, "_windows_job", lambda process, memory: None)
    monkeypatch.setattr(real.mod._NativeProcess, "resume", lambda self: pytest.fail("resumed without a job"))
    assert real.mod.version()["error"]["code"] == "reader_failed"
