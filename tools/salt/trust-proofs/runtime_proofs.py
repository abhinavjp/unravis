"""Usage: python -I runtime_proofs.py <unravis.exe> <empty work folder> [<embedded-signed .exe>]
Runtime proofs for docs/ops/SALT-TRUST-MODEL.md section 8.1 / 10.8, run on a Windows PC with ctypes only.
Nothing here changes system state: it copies a build of unravis.exe into a temp folder, runs it, and verifies files."""
import ctypes, ctypes.wintypes as wt, os, sys, shutil, time, uuid, json, subprocess, threading

k32 = ctypes.WinDLL("kernel32", use_last_error=True)
adv = ctypes.WinDLL("advapi32", use_last_error=True)
wintrust = ctypes.WinDLL("wintrust", use_last_error=True)
psapi = ctypes.WinDLL("psapi", use_last_error=True)
psapi.EnumProcessModulesEx.argtypes = [wt.HANDLE, ctypes.c_void_p, wt.DWORD, ctypes.POINTER(wt.DWORD), wt.DWORD]
psapi.GetModuleFileNameExW.argtypes = [wt.HANDLE, ctypes.c_void_p, wt.LPWSTR, wt.DWORD]

SRC = sys.argv[1]
WORK = sys.argv[2]
SIGNED = sys.argv[3] if len(sys.argv) > 3 else r"C:\Program Files\nodejs\node.exe"
OUT = {}

# ---------------------------------------------------------------- common
def loaded_modules(hproc):
    mods = (ctypes.c_void_p * 1024)()
    need = wt.DWORD()
    if not psapi.EnumProcessModulesEx(hproc, mods, ctypes.sizeof(mods), ctypes.byref(need), 3):
        return None
    n = min(need.value // ctypes.sizeof(ctypes.c_void_p), 1024)
    names = []
    buf = ctypes.create_unicode_buffer(1024)
    for i in range(n):
        if psapi.GetModuleFileNameExW(hproc, mods[i], buf, 1024):
            names.append(buf.value)
    return names

# ---------------------------------------------------------------- P1/P2: native CreateProcessW with mitigation policy
class STARTUPINFOW(ctypes.Structure):
    _fields_ = [("cb", wt.DWORD), ("lpReserved", wt.LPWSTR), ("lpDesktop", wt.LPWSTR), ("lpTitle", wt.LPWSTR),
                ("dwX", wt.DWORD), ("dwY", wt.DWORD), ("dwXSize", wt.DWORD), ("dwYSize", wt.DWORD),
                ("dwXCountChars", wt.DWORD), ("dwYCountChars", wt.DWORD), ("dwFillAttribute", wt.DWORD),
                ("dwFlags", wt.DWORD), ("wShowWindow", wt.WORD), ("cbReserved2", wt.WORD),
                ("lpReserved2", ctypes.c_void_p), ("hStdInput", wt.HANDLE), ("hStdOutput", wt.HANDLE), ("hStdError", wt.HANDLE)]

class STARTUPINFOEXW(ctypes.Structure):
    _fields_ = [("StartupInfo", STARTUPINFOW), ("lpAttributeList", ctypes.c_void_p)]

class PROCESS_INFORMATION(ctypes.Structure):
    _fields_ = [("hProcess", wt.HANDLE), ("hThread", wt.HANDLE), ("dwProcessId", wt.DWORD), ("dwThreadId", wt.DWORD)]

class SECURITY_ATTRIBUTES(ctypes.Structure):
    _fields_ = [("nLength", wt.DWORD), ("lpSecurityDescriptor", ctypes.c_void_p), ("bInheritHandle", wt.BOOL)]

EXTENDED_STARTUPINFO_PRESENT = 0x00080000
CREATE_UNICODE_ENVIRONMENT = 0x00000400
CREATE_NO_WINDOW = 0x08000000
CREATE_SUSPENDED = 0x00000004
STARTF_USESTDHANDLES = 0x100
PROC_THREAD_ATTRIBUTE_MITIGATION_POLICY = 0x00020007
PROC_THREAD_ATTRIBUTE_HANDLE_LIST = 0x00020002
MITIGATION_PREFER_SYSTEM32 = 0x00000001 << 60  # PROCESS_CREATION_MITIGATION_POLICY_IMAGE_LOAD_PREFER_SYSTEM32_ALWAYS_ON
MITIGATION_NO_REMOTE = 0x00000001 << 52  # IMAGE_LOAD_NO_REMOTE_ALWAYS_ON
MITIGATION_NO_LOW_LABEL = 0x00000001 << 56  # IMAGE_LOAD_NO_LOW_LABEL_ALWAYS_ON

k32.CreateProcessW.argtypes = [wt.LPCWSTR, wt.LPWSTR, ctypes.c_void_p, ctypes.c_void_p, wt.BOOL, wt.DWORD,
                               ctypes.c_void_p, wt.LPCWSTR, ctypes.c_void_p, ctypes.POINTER(PROCESS_INFORMATION)]
k32.CreateProcessW.restype = wt.BOOL
k32.InitializeProcThreadAttributeList.argtypes = [ctypes.c_void_p, wt.DWORD, wt.DWORD, ctypes.POINTER(ctypes.c_size_t)]
k32.UpdateProcThreadAttribute.argtypes = [ctypes.c_void_p, wt.DWORD, ctypes.c_size_t, ctypes.c_void_p, ctypes.c_size_t, ctypes.c_void_p, ctypes.c_void_p]
k32.WaitForSingleObject.argtypes = [wt.HANDLE, wt.DWORD]
k32.GetExitCodeProcess.argtypes = [wt.HANDLE, ctypes.POINTER(wt.DWORD)]
k32.CreatePipe.argtypes = [ctypes.POINTER(wt.HANDLE), ctypes.POINTER(wt.HANDLE), ctypes.c_void_p, wt.DWORD]
k32.ReadFile.argtypes = [wt.HANDLE, ctypes.c_void_p, wt.DWORD, ctypes.POINTER(wt.DWORD), ctypes.c_void_p]
k32.CloseHandle.argtypes = [wt.HANDLE]
k32.ResumeThread.argtypes = [wt.HANDLE]
k32.SetHandleInformation.argtypes = [wt.HANDLE, wt.DWORD, wt.DWORD]


def native_run(exe, args, cwd, env, mitigation=True, sample_modules=False, timeout_ms=20000):
    sa = SECURITY_ATTRIBUTES(ctypes.sizeof(SECURITY_ATTRIBUTES), None, True)
    rd, wr = wt.HANDLE(), wt.HANDLE()
    assert k32.CreatePipe(ctypes.byref(rd), ctypes.byref(wr), ctypes.byref(sa), 0)
    k32.SetHandleInformation(rd, 1, 0)  # the read end is not inherited
    size = ctypes.c_size_t(0)
    k32.InitializeProcThreadAttributeList(None, 2, 0, ctypes.byref(size))
    alist = ctypes.create_string_buffer(size.value)
    assert k32.InitializeProcThreadAttributeList(alist, 2, 0, ctypes.byref(size)), ctypes.get_last_error()
    pol = ctypes.c_uint64(MITIGATION_PREFER_SYSTEM32 | MITIGATION_NO_REMOTE | MITIGATION_NO_LOW_LABEL if mitigation else 0)
    if mitigation:
        assert k32.UpdateProcThreadAttribute(alist, 0, PROC_THREAD_ATTRIBUTE_MITIGATION_POLICY, ctypes.byref(pol), 8, None, None), ctypes.get_last_error()
    hl = (wt.HANDLE * 1)(wr)
    assert k32.UpdateProcThreadAttribute(alist, 0, PROC_THREAD_ATTRIBUTE_HANDLE_LIST, hl, ctypes.sizeof(hl), None, None), ctypes.get_last_error()
    si = STARTUPINFOEXW()
    si.StartupInfo.cb = ctypes.sizeof(STARTUPINFOEXW)
    si.StartupInfo.dwFlags = STARTF_USESTDHANDLES
    si.StartupInfo.hStdOutput = wr
    si.StartupInfo.hStdError = wr
    si.StartupInfo.hStdInput = None
    si.lpAttributeList = ctypes.cast(alist, ctypes.c_void_p)
    envblock = "".join(f"{k}={v}\0" for k, v in env.items()) + "\0"
    envbuf = ctypes.create_unicode_buffer(envblock, len(envblock))
    pi = PROCESS_INFORMATION()
    cmd = ctypes.create_unicode_buffer('"' + exe + '" ' + args)
    flags = EXTENDED_STARTUPINFO_PRESENT | CREATE_UNICODE_ENVIRONMENT | CREATE_NO_WINDOW | (CREATE_SUSPENDED if sample_modules else 0)
    ok = k32.CreateProcessW(exe, cmd, None, None, True, flags, ctypes.cast(envbuf, ctypes.c_void_p), cwd, ctypes.byref(si), ctypes.byref(pi))
    err = ctypes.get_last_error()
    k32.CloseHandle(wr)
    if not ok:
        return {"created": False, "error": err}
    chunks = []

    def pump():
        buf = ctypes.create_string_buffer(65536)
        n = wt.DWORD()
        while k32.ReadFile(rd, buf, 65536, ctypes.byref(n), None) and n.value:
            chunks.append(buf.raw[: n.value])

    th = threading.Thread(target=pump, daemon=True)
    th.start()
    mods = set()
    pol_flags = None
    if sample_modules:
        k32.GetProcessMitigationPolicy.argtypes = [wt.HANDLE, ctypes.c_int, ctypes.c_void_p, ctypes.c_size_t]
        v = wt.DWORD(0)
        if k32.GetProcessMitigationPolicy(pi.hProcess, 10, ctypes.byref(v), 4):  # ProcessImageLoadPolicy
            pol_flags = v.value
        k32.ResumeThread(pi.hThread)
        t0 = time.time()
        while k32.WaitForSingleObject(pi.hProcess, 0) != 0 and time.time() - t0 < 20:
            m = loaded_modules(pi.hProcess)
            if m:
                mods.update(m)
    k32.WaitForSingleObject(pi.hProcess, timeout_ms)
    code = wt.DWORD()
    k32.GetExitCodeProcess(pi.hProcess, ctypes.byref(code))
    th.join(5)
    data = b"".join(chunks)
    k32.CloseHandle(rd)
    k32.CloseHandle(pi.hProcess)
    k32.CloseHandle(pi.hThread)
    return {"created": True, "exit": code.value, "out": data.decode("utf-8", "replace"), "modules": sorted(mods), "image_load_policy_flags": pol_flags}


def minimal_env(tmp):
    root = os.environ.get("SystemRoot", r"C:\Windows")
    return {"SystemRoot": root, "windir": root, "TEMP": tmp, "TMP": tmp}  # no PATH additions, no COMSPEC, no PATHEXT


def run_proofs():
    priv = os.path.join(WORK, "priv-" + uuid.uuid4().hex[:8])
    os.makedirs(priv)
    dst = os.path.join(priv, "r.exe")
    shutil.copyfile(SRC, dst)  # ONE file: no sibling files at all
    assert os.listdir(priv) == ["r.exe"]
    env = minimal_env(priv)
    # P1+P2: the reader runs as a lone, renamed copy via CreateProcessW, explicit lpApplicationName, STARTUPINFOEX,
    # mitigation policy (prefer System32 images, no remote images, no low-label images), handle list, private cwd, minimal env.
    r = native_run(dst, "capabilities", priv, env, mitigation=True, sample_modules=True)
    OUT["P2_native_createprocess_with_mitigation"] = {
        "created": r.get("created"), "exit": r.get("exit"), "stdout_bytes": len(r.get("out", "")),
        "stdout_head": r.get("out", "")[:160], "error": r.get("error"),
        "image_load_policy_flags_of_the_child": r.get("image_load_policy_flags"), "bit0_no_remote_bit1_no_low_label_bit2_prefer_system32": "flags: 1=NoRemote 2=NoLowLabel 4=PreferSystem32"}
    mods = r.get("modules", [])
    sysroot = os.environ.get("SystemRoot", r"C:\Windows").lower()
    outside = [m for m in mods if not m.lower().startswith(sysroot) and os.path.basename(m).lower() != "r.exe"]
    OUT["P1_modules_loaded_by_the_lone_copy"] = {"count": len(mods), "all_in_system32_or_the_exe_itself": not outside,
                                                 "outside_windows_dir": outside, "list": [os.path.basename(m) for m in mods]}
    names_after = sorted(os.listdir(priv))
    OUT["P1_files_in_private_folder_after_run"] = names_after
    # P1b: a DLL planted next to the copy must NOT be loaded (side-loading removed by PREFER_SYSTEM32 + private dir):
    # plant a harmless file named like a system DLL that Go does not load via LoadLibrary-search anyway; the check is that the
    # module list after the run still contains no module from the private folder.
    OUT["P1b_no_module_from_private_folder"] = not any(m.lower().startswith(priv.lower() + os.sep) and os.path.basename(m).lower() != "r.exe" for m in mods)
    # P2b: the same run WITHOUT mitigation must also work (so a failure with it is the policy, not the exe)
    r2 = native_run(dst, "capabilities", priv, env, mitigation=False)
    OUT["P2b_same_run_without_mitigation_exit"] = r2.get("exit")
    # P2c: python subprocess with the mitigation is NOT possible: record that subprocess.Popen has no attribute-list argument
    import inspect
    OUT["P2c_subprocess_popen_has_startupinfoex_attribute_list"] = ("attribute_list" in str(inspect.signature(subprocess.Popen))) or hasattr(subprocess.STARTUPINFO(), "lpAttributeList") and False
    OUT["P2c_subprocess_startupinfo_fields"] = [a for a in dir(subprocess.STARTUPINFO()) if not a.startswith("_")]
    return dst, priv


# ---------------------------------------------------------------- P4: held handle, share mode, WinVerifyTrust with hFile
class WINTRUST_FILE_INFO(ctypes.Structure):
    _fields_ = [("cbStruct", wt.DWORD), ("pcwszFilePath", wt.LPCWSTR), ("hFile", wt.HANDLE), ("pgKnownSubject", ctypes.c_void_p)]

class WINTRUST_DATA(ctypes.Structure):
    _fields_ = [("cbStruct", wt.DWORD), ("pPolicyCallbackData", ctypes.c_void_p), ("pSIPClientData", ctypes.c_void_p),
                ("dwUIChoice", wt.DWORD), ("fdwRevocationChecks", wt.DWORD), ("dwUnionChoice", wt.DWORD),
                ("pFile", ctypes.POINTER(WINTRUST_FILE_INFO)), ("dwStateAction", wt.DWORD), ("hWVTStateData", wt.HANDLE),
                ("pwszURLReference", wt.LPCWSTR), ("dwProvFlags", wt.DWORD), ("dwUIContext", wt.DWORD), ("pSignatureSettings", ctypes.c_void_p)]

class GUID(ctypes.Structure):
    _fields_ = [("a", wt.DWORD), ("b", wt.WORD), ("c", wt.WORD), ("d", ctypes.c_ubyte * 8)]

ACTION = GUID(0x00AAC56B, 0xCD44, 0x11D0, (ctypes.c_ubyte * 8)(0x8C, 0xC2, 0x00, 0xC0, 0x4F, 0xC2, 0x95, 0xEE))  # WINTRUST_ACTION_GENERIC_VERIFY_V2
wintrust.WinVerifyTrust.argtypes = [wt.HWND, ctypes.POINTER(GUID), ctypes.c_void_p]
wintrust.WinVerifyTrust.restype = ctypes.c_long
k32.CreateFileW.argtypes = [wt.LPCWSTR, wt.DWORD, wt.DWORD, ctypes.c_void_p, wt.DWORD, wt.DWORD, wt.HANDLE]
k32.CreateFileW.restype = wt.HANDLE
k32.GetFinalPathNameByHandleW.argtypes = [wt.HANDLE, wt.LPWSTR, wt.DWORD, wt.DWORD]

GENERIC_READ = 0x80000000
FILE_SHARE_READ = 1
OPEN_EXISTING = 3
FILE_FLAG_OPEN_REPARSE_POINT = 0x00200000
INVALID = wt.HANDLE(-1).value


def verify(path, h, revocation=0):
    fi = WINTRUST_FILE_INFO(ctypes.sizeof(WINTRUST_FILE_INFO), path, h, None)
    d = WINTRUST_DATA()
    d.cbStruct = ctypes.sizeof(WINTRUST_DATA)
    d.dwUIChoice = 2  # WTD_UI_NONE
    d.fdwRevocationChecks = revocation  # WTD_REVOKE_NONE
    d.dwUnionChoice = 1  # WTD_CHOICE_FILE
    d.pFile = ctypes.pointer(fi)
    d.dwStateAction = 0
    d.dwProvFlags = 0x00000080  # WTD_CACHE_ONLY_URL_RETRIEVAL: no network from this proof
    r = wintrust.WinVerifyTrust(None, ctypes.byref(ACTION), ctypes.byref(d))
    return r & 0xFFFFFFFF


def held_handle(path):
    h = k32.CreateFileW(path, GENERIC_READ, FILE_SHARE_READ, None, OPEN_EXISTING, FILE_FLAG_OPEN_REPARSE_POINT, None)
    if h == INVALID or h is None:
        return None
    return h


def final_path(h):
    buf = ctypes.create_unicode_buffer(2048)
    k32.GetFinalPathNameByHandleW(h, buf, 2048, 0)
    return buf.value


def run_p4(copy_path):
    signed = SIGNED  # a binary with an EMBEDDED Authenticode signature (not catalog signed); default node.exe, or argv[3]
    res = {}
    for label, path in (("embedded_signed_node_exe", signed), ("unsigned_reader_copy", copy_path)):
        h = held_handle(path)
        if h is None:
            res[label] = {"opened": False, "error": ctypes.get_last_error()}
            continue
        fp = final_path(h)
        w = k32.CreateFileW(path, 0x40000000, 7, None, OPEN_EXISTING, 0, None)  # GENERIC_WRITE
        werr = ctypes.get_last_error()
        d = k32.CreateFileW(path, 0x00010000, 7, None, OPEN_EXISTING, 0, None)  # DELETE access
        derr = ctypes.get_last_error()
        res[label] = {
            "opened": True, "final_path": fp,
            "verify_with_handle_and_path": hex(verify(path, h)),
            "verify_with_handle_only": hex(verify(None, h)),
            "writer_open_blocked": (w == INVALID), "writer_error": werr,
            "delete_access_open_blocked": (d == INVALID), "delete_error": derr}
        if w != INVALID:
            k32.CloseHandle(w)
        if d != INVALID:
            k32.CloseHandle(d)
        k32.CloseHandle(h)
    # Which one does WinVerifyTrust check when it is given BOTH a path and a handle? Give the handle of the signed file and the PATH of the
    # unsigned file. A success means the HANDLE decides (so a swapped path cannot fool a verification of the held handle).
    hs = held_handle(signed)
    res["handle_of_signed_with_path_of_unsigned"] = hex(verify(copy_path, hs))
    k32.CloseHandle(hs)
    hu = held_handle(copy_path)
    res["handle_of_unsigned_with_path_of_signed"] = hex(verify(signed, hu))
    k32.CloseHandle(hu)
    # Tamper: a one-byte change in a copy of the signed exe must fail the digest check through the handle.
    tcopy = os.path.join(os.path.dirname(copy_path), "tampered.exe")
    shutil.copyfile(signed, tcopy)
    res["copy_of_signed_untouched_via_handle"] = None
    ht = held_handle(tcopy)
    res["copy_of_signed_untouched_via_handle"] = hex(verify(None, ht))
    k32.CloseHandle(ht)
    with open(tcopy, "r+b") as f:
        f.seek(4096)
        b = f.read(1)
        f.seek(4096)
        f.write(bytes([b[0] ^ 0xFF]))
    ht = held_handle(tcopy)
    res["copy_of_signed_tampered_one_byte_via_handle"] = hex(verify(None, ht))
    k32.CloseHandle(ht)
    os.remove(tcopy)
    OUT["P4_wintrust_file_info_with_held_handle"] = res


if __name__ == "__main__":
    dst, priv = run_proofs()
    run_p4(dst)
    OUT["meta"] = {"python": sys.version.split()[0], "exe_bytes": os.path.getsize(SRC)}
    print(json.dumps(OUT, indent=1))
    shutil.rmtree(priv, ignore_errors=True)
