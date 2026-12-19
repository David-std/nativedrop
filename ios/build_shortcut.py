"""Build the NativeDrop iOS workflow. Apple signing and runtime testing are separate."""
import pathlib
import plistlib
import re
import uuid

ROOT = pathlib.Path(__file__).resolve().parent.parent
PAIR_FILE = "NativeDrop-pair-v7.json"
SHORTCUTS_FOLDER = {"displayName": "Shortcuts",
    "fileLocation": {"WFFileLocationType": "Shortcuts", "relativeSubpath": ""},
    "filename": "Documents"}
A = []

def uid():
    return str(uuid.uuid4()).upper()

def add(name, **params):
    params.setdefault("UUID", uid())
    A.append({"WFWorkflowActionIdentifier": "is.workflow.actions." + name,
              "WFWorkflowActionParameters": params})
    return params["UUID"]

def out(u, name):
    return {"Type": "ActionOutput", "OutputUUID": u, "OutputName": name}

def var(name):
    return {"Type": "Variable", "VariableName": name}

def att(ref):
    return {"WFSerializationType": "WFTextTokenAttachment", "Value": ref}

def tok(*parts):
    s, ranges = "", {}
    for part in parts:
        if isinstance(part, dict):
            ranges["{%d, 1}" % (len(s.encode("utf-16-le")) // 2)] = part
            s += "\ufffc"
        else:
            s += part
    return {"WFSerializationType": "WFTextTokenString",
            "Value": {"string": s, "attachmentsByRange": ranges}}

def text(*parts):
    return out(add("gettext", WFTextActionText=tok(*parts) if any(isinstance(x, dict) for x in parts)
                   else "".join(parts)), "Text")

def setvar(name, ref):
    add("setvariable", WFVariableName=name, WFInput=att(ref))

def dictionary(ref):
    return out(add("detect.dictionary", WFInput=att(ref)), "Dictionary")

def key(ref, name):
    return out(add("getvalueforkey", WFInput=att(ref), WFDictionaryKey=name,
                   WFGetDictionaryValueType="Value"), "Dictionary Value")

def begin(ref, code, compare=None):
    group = uid()
    params = {"GroupingIdentifier": group, "WFControlFlowMode": 0, "WFCondition": code,
              "WFInput": {"Type": "Variable", "Variable": att(ref)}}
    if compare is not None:
        if code in (0, 1, 2, 3):
            params["WFNumberValue"] = compare
        else:
            params["WFConditionalActionString"] = tok(compare) if isinstance(compare, dict) else compare
    add("conditional", **params)
    return group

def otherwise(group):
    add("conditional", GroupingIdentifier=group, WFControlFlowMode=1)

def end(group):
    add("conditional", GroupingIdentifier=group, WFControlFlowMode=2)

def show(value):
    add("showresult", Text=tok(value) if isinstance(value, dict) else value)

def notify(*parts):
    add("notification", WFNotificationActionTitle="NativeDrop",
        WFNotificationActionBody=tok(*parts) if any(isinstance(x, dict) for x in parts)
        else "".join(parts), WFNotificationActionSound=False)

def complete():
    # No output or dialog: Shortcuts owns the running/completion UI.
    add("vibrate")
    add("exit")

def fail(message):
    notify(message)
    add("exit")

def read_pair():
    return out(add("documentpicker.open", WFFile=SHORTCUTS_FOLDER,
                   WFGetFilePath=PAIR_FILE, WFShowFilePicker=False,
                   WFFileErrorIfNotFound=False), "File")

def count(ref, mode="Items"):
    return out(add("count", Input=att(ref), WFInput=att(ref), WFCountType=mode), "Count")

# Test the wire value rather than the localized display name of a Boolean.
OK_PATTERN = r'"ok"\s*:\s*true(?=\s*[,}])'
ERROR_PATTERN = r'"ok"\s*:\s*false(?=\s*[,}])'
assert re.search(OK_PATTERN, '{"message":"Archivo enviado","ok":true}')
assert not re.search(OK_PATTERN, '{"ok":false,"message":"Error"}')

def match_text(ref, pattern, sensitive=True):
    return out(add("text.match", WFMatchTextPattern=pattern,
                   WFMatchTextCaseSensitive=sensitive, text=tok(ref)), "Matches")

def finish_send(response):
    response = text(response)
    g = begin(match_text(response, OK_PATTERN), 100)
    complete()
    otherwise(g)
    f = begin(match_text(response, ERROR_PATTERN), 100)
    msg = text(key(dictionary(response), "message"))
    fail(msg)
    otherwise(f)
    fail("No se pudo confirmar la transferencia.")
    end(f)
    end(g)

def require(ref, message):
    g = begin(ref, 101)
    fail(message)
    end(g)

def require_match(ref, pattern, message):
    match = out(add("text.match", WFMatchTextPattern=pattern,
                    WFMatchTextCaseSensitive=True, text=tok(ref)), "Matches")
    require(match, message)
    return match

def match_group(match, index):
    return text(out(add("text.match.getgroup", matches=att(match),
                        WFGetGroupType="Group At Index", WFGroupIndex=index),
                    "Group from Matched Text"))

def ssh_raw(op, payload=None):
    params = dict(WFSSHHost=tok(var("Host")), WFSSHPort="47831",
                  WFSSHUser="nativedrop", WFSSHAuthenticationType="Password",
                  WFSSHPassword=tok(var("PairKey")), WFSSHScript=op)
    if payload is not None:
        params["WFInput"] = att(payload)
    else:
        params["WFInput"] = att(text(""))
    return out(add("runsshscript", **params), "Shell Script Result")

def ssh(op, payload=None):
    return dictionary(text(ssh_raw(op, payload)))

def kind(ref):
    return text(out(add("getitemtype", WFInput=att(ref)), "Type"))

def filename_token(ref):
    return out(add("base64encode", WFInput=att(ref), WFEncodeMode="Encode",
                   WFBase64LineBreakMode="None"), "Base64 Encoded")

def sha256(ref):
    return out(add("hash", WFHashType="SHA256", WFInput=att(ref)), "Hash")

# Get the name of the native content item, not a textual representation of it.
def item_name(ref):
    return text(out(add("getitemname", WFInput=att(ref), WFGetWebPageTitle=False), "Name"))

def file_detail(ref, detail):
    return text(out(add("properties.files", WFFolder=att(ref), WFInput=att(ref),
                        WFContentItemPropertyName=detail), "Details of Files"))

TEMPORARY_NAME_PATTERN = r"(?i)^(?:(?:Clipboard|Portapapeles)(?:\s|$)|(?:PDF File|Archivo PDF|File|Image|Imagen|Archivo recibido)(?:\.[a-z0-9]{1,10})?$)"

# Test the actual iOS-generated names, including the observed narrow no-break space.
for temporary in ("Clipboard dic 14, 2026, 2.20 a.m.",
                  "Clipboard dic 14, 2026, 2.20 a.m.",
                  "Portapapeles 14.12", "PDF File.pdf", "Archivo recibido.zip"):
    assert re.search(TEMPORARY_NAME_PATTERN, temporary), temporary
for original in ("Informe final.pdf", "proyecto.zip", "foto vacaciones.jpg", "ClipboardManager.zip"):
    assert not re.search(TEMPORARY_NAME_PATTERN, original), original

def temporary_name(ref):
    return out(add("text.match", WFMatchTextPattern=TEMPORARY_NAME_PATTERN,
                   WFMatchTextCaseSensitive=False, text=tok(ref)), "Matches")

# A path is only a possible source of the original basename. Never transmit
# the path, and reject synthetic names and UUID-like temporary filenames.
PATH_BASENAME_PATTERN = r"/([^/]+)$"
PATH_NAME_PATTERN = r"(?i)^(?![0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}(?:\.|$))(?![0-9a-f]{24,}(?:\.|$))[^/\\\r\n]+\.[a-z0-9]{1,16}$"
for candidate in ("proyecto final.zip", "Informe.pdf", "foto.jpg"):
    assert re.fullmatch(PATH_NAME_PATTERN,candidate), candidate
for candidate in ("6d4ea10b-407c-42be-8841-5aa1dfc874d6.pdf", "folder/file.zip", "file"):
    assert not re.fullmatch(PATH_NAME_PATTERN,candidate), candidate

def recover_candidate(candidate):
    present = begin(candidate, 100)
    meaningful = begin(temporary_name(candidate), 101)
    setvar("TransferName", candidate)
    end(meaningful)
    end(present)

def file_name(ref):
    # Inspect the native item's own metadata. No file picker, no new
    # clipboard read and no conversion of the transferred bytes.
    setvar("TransferName", item_name(ref))
    synthetic = begin(temporary_name(var("TransferName")), 100)
    recover_candidate(file_detail(ref, "Name"))
    still_synthetic = begin(temporary_name(var("TransferName")), 100)
    path = file_detail(ref, "File Path")
    basename_match = match_text(path, PATH_BASENAME_PATTERN)
    has_basename = begin(basename_match, 100)
    candidate = match_group(basename_match, 1)
    valid_name = begin(match_text(candidate, PATH_NAME_PATTERN), 100)
    recover_candidate(candidate)
    end(valid_name)
    end(has_basename)
    end(still_synthetic)
    end(synthetic)
    # When all available metadata is synthetic, let Windows infer the type
    # from the verified bytes and assign COPY_YYMMDD_HHMMSS. COPY_ is
    # the fallback marker, not a recovered filename.
    missing = begin(var("TransferName"), 101)
    setvar("TransferName", text("COPY_"))
    end(missing)
    synthetic = begin(temporary_name(var("TransferName")), 100)
    setvar("TransferName", text("COPY_"))
    end(synthetic)
    return var("TransferName")

add("comment", WFCommentActionText="NativeDrop. Conecta ambos dispositivos a la misma red local. "
    "Verifica la identidad SSH en Windows si iOS te lo solicita. "
    "La vinculación se solicita una sola vez. Usa el enlace de recuperación documentado para cambiar de equipo.")

def scan_pair():
    qr = out(add("scanbarcode"), "QR/Bar Code")
    qr_text = text(qr)
    require(qr_text, "No se pudo leer el QR. Escanea el código de NativeDrop en Windows.")
    setvar("PairingText", qr_text)

octet = r"(?:25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])"
private_ip = (r"(?:10\." + octet + r"\." + octet + r"\." + octet
              + r"|192\.168\." + octet + r"\." + octet
              + r"|172\.(?:1[6-9]|2[0-9]|3[01])\." + octet + r"\." + octet + r")")
host_pattern = r"(?:nativedrop-[0-9a-f]{24}\.local|" + private_ip + r")"
pair_pattern = (r'^\s*\{\s*"h"\s*:\s*"(' + host_pattern
                + r')"\s*,\s*"k"\s*:\s*"([0-9a-f]{32})"\s*\}\s*$')
# Test both valid and invalid payloads before emitting the Shortcuts actions.
sample_key = "0123456789abcdef" * 2
for ip in ("10.0.0.1", "172.16.0.1", "172.31.255.254", "192.168.1.254", "nativedrop-0123456789abcdef01234567.local"):
    example = '{"h":"' + ip + '","k":"' + sample_key + '"}'
    assert re.fullmatch(pair_pattern, example).groups() == (ip, sample_key)
for ip in ("8.8.8.8", "127.0.0.1", "192.168.1.256", "172.32.0.1", "192.168.1.1:22", ""):
    assert re.fullmatch(pair_pattern, '{"h":"' + ip + '","k":"' + sample_key + '"}') is None
assert re.fullmatch(pair_pattern, '{"h":"192.168.1.1","k":"bad"}') is None
assert re.fullmatch(pair_pattern, '{"h":"192.168.1.1","k":"' + sample_key + '","extra":1}') is None

def parse_pair():
    pair_text = text(var("PairingText"))
    pair_match = require_match(pair_text, pair_pattern,
        "No se pudo interpretar el QR de NativeDrop (ND-QR-02). Abre el programa en Windows y vuelve a escanear su código.")
    host = match_group(pair_match, 1)
    password = match_group(pair_match, 2)
    require(host, "No se pudo extraer la dirección del QR (ND-QR-03).")
    require(password, "No se pudo extraer la clave del QR (ND-QR-04).")
    # Only the two captured, validated fields reach the SSH action.
    setvar("Host", host)
    setvar("PairKey", password)


def save_pair():
    ping = text(ssh_raw("nd-ping"))
    require_match(ping, r'"ok"\s*:\s*true', "No se pudo confirmar la conexión con NativeDrop (ND-SSH-01).")
    config = text('{"h":"', var("Host"), '","k":"', var("PairKey"), '"}')
    named_config = out(add("setitemname", WFInput=att(config), WFName=PAIR_FILE,
                           WFDontIncludeFileExtension=True), "Renamed Item")
    add("documentpicker.save", WFInput=att(named_config), WFFolder=SHORTCUTS_FOLDER,
        WFAskWhereToSave=False, WFSaveFileOverwrite=True, WFFileDestinationPath=PAIR_FILE)
    # Read back the exact same location rather than assuming the save succeeded.
    check_file = read_pair()
    check_group = begin(check_file, 100)
    check_text = text(check_file)
    matches_saved = begin(check_text, 4, config)
    add("comment", WFCommentActionText="Vinculación guardada correctamente.")
    otherwise(matches_saved)
    notify("Conectado, pero no se pudo recuperar la configuración guardada.")
    end(matches_saved)
    otherwise(check_group)
    notify("Conectado, pero no se pudo guardar la vinculación. Revisa la carpeta Shortcuts en Archivos.")
    end(check_group)

# Configurations from v6 used only a static IP. A single new scan is needed
# to acquire the persistent hostname; the Windows key and pairing secret remain.
def clipboard_item():
    setvar("TransferItem", out(add("getclipboard"), "Clipboard"))

def emit_send():
    clip = var("TransferItem")
    require(clip, "No se detectó ningún elemento para enviar.")
    multiple = begin(count(clip), 2, 1)
    fail("Copia o comparte un solo elemento para enviar.")
    end(multiple)
    # Existing runtime-type comparisons avoid locale-dependent type labels.
    clip_type = kind(clip)
    plain_type = kind(text("NativeDrop"))
    url_type = kind(out(add("url", WFURLActionURL="https://example.invalid/"), "URL"))
    setvar("SendKind", text("file"))
    for known in (plain_type, url_type):
        g = begin(clip_type, 4, known)
        setvar("SendKind", text("text"))
        end(g)
    g = begin(var("SendKind"), 4, "text")
    finish_send(ssh_raw("nd-send-text", text(clip)))
    otherwise(g)
    filename = file_name(clip)
    digest = text(sha256(clip))
    require_match(digest, r"^[0-9A-Fa-f]{64}$",
                  "No se pudo comprobar el archivo.")
    name_token = filename_token(text(filename))
    finish_send(ssh_raw(tok("nd-upload ", digest, " ", name_token), clip))
    end(g)

# Keep animated or unusual image formats as original files in the share sheet.
RECEIVE_IMAGE_PATTERN = r"(?i)\.(?:png|jpe?g|heic|heif|webp|tiff?|bmp)$"
assert all(re.search(RECEIVE_IMAGE_PATTERN, n) for n in ("photo.PNG", "IMG_1234.HEIC", "a.jpeg", "a.webp"))
assert not any(re.search(RECEIVE_IMAGE_PATTERN, n) for n in ("a.pptx", "a.pdf", "a.docx", "a.mp4", "a.m4a", "a.zip", "a.png.zip", "a.gif", "a"))

def emit_receive():
    reply = ssh("nd-receive-info")
    received_kind = text(key(reply, "kind"))
    g = begin(received_kind, 4, "text")
    content = text(key(reply, "text"))
    add("setclipboard", WFInput=att(content), WFLocalOnly=True)
    complete()
    otherwise(g)
    f = begin(received_kind, 4, "file")
    filename = key(reply, "name")
    digest = text(key(reply, "sha256"))
    require_match(digest, r"^[0-9A-Fa-f]{64}$", "No se pudo preparar el archivo de Windows.")
    file_data = ssh_raw(tok("nd-download ", digest))
    received_digest = text(sha256(file_data))
    intact = begin(received_digest, 4, digest)
    renamed = out(add("setitemname", WFInput=att(file_data), WFName=tok(filename),
                      WFDontIncludeFileExtension=True), "Renamed Item")
    # Only known image extensions are candidates for native image conversion.
    # Documents and other binary files retain their original bytes and name.
    image = begin(match_text(text(filename), RECEIVE_IMAGE_PATTERN), 100)
    images = out(add("detect.images", WFInput=att(renamed)), "Images")
    has_image = begin(images, 100)
    single_image = begin(count(images), 0, 1)
    add("setclipboard", WFInput=att(images), WFLocalOnly=True)
    complete()
    end(single_image)
    end(has_image)
    end(image)
    add("share", WFInput=att(renamed))
    complete()
    otherwise(intact)
    fail("El archivo no llegó íntegro. Intenta recibirlo nuevamente.")
    end(intact)
    otherwise(f)
    fail(key(reply, "message"))
    end(f)
    end(g)

# Explicit recovery is invoked only by a dedicated Shortcuts URL (or by
# sharing the exact control phrase). It cannot replace a pairing without a
# confirmed scan and successful authenticated ping.
RECOVERY_INPUT = "nativedrop:pair:v7"
shared_input = {"Type": "ExtensionInput"}
has_recovery_input = begin(shared_input, 100)
single_recovery_input = begin(count(shared_input), 0, 1)
recovery_type = begin(kind(shared_input), 4, kind(text(RECOVERY_INPUT)))
recovery = begin(text(shared_input), 4, RECOVERY_INPUT)
recover_group = uid()
menu = "choosefrommenu"
add(menu, GroupingIdentifier=recover_group, WFControlFlowMode=0,
    WFMenuPrompt="NativeDrop", WFMenuItems=["Vincular equipo", "Cancelar"])
add(menu, GroupingIdentifier=recover_group, WFControlFlowMode=1, WFMenuItemTitle="Vincular equipo")
scan_pair()
parse_pair()
save_pair()
complete()
add(menu, GroupingIdentifier=recover_group, WFControlFlowMode=1, WFMenuItemTitle="Cancelar")
add("exit")
add(menu, GroupingIdentifier=recover_group, WFControlFlowMode=2)
end(recovery)
end(recovery_type)
end(single_recovery_input)
end(has_recovery_input)

# Pair automatically if the saved configuration is absent or invalid.
# Keep the same filename so users upgrading a paired shortcut do not re-scan.
setvar("PairingText", text(""))
saved = read_pair()
exists = begin(saved, 100)
setvar("PairingText", text(saved))
end(exists)
valid = begin(match_text(var("PairingText"), pair_pattern), 100)
parse_pair()
otherwise(valid)
scan_pair()
parse_pair()
save_pair()
end(valid)

# Sharing is already an explicit instruction to send.
shared = begin(shared_input, 100)
setvar("TransferItem", shared_input)
setvar("Direction", text("send"))
otherwise(shared)
group = uid()
titles = ["Enviar", "Recibir"]
add(menu, GroupingIdentifier=group, WFControlFlowMode=0,
    WFMenuPrompt="NativeDrop", WFMenuItems=titles)
add(menu, GroupingIdentifier=group, WFControlFlowMode=1, WFMenuItemTitle=titles[0])
clipboard_item()
setvar("Direction", text("send"))
add(menu, GroupingIdentifier=group, WFControlFlowMode=1, WFMenuItemTitle=titles[1])
setvar("Direction", text("receive"))
add(menu, GroupingIdentifier=group, WFControlFlowMode=2)
end(shared)

direction = begin(var("Direction"), 4, "send")
emit_send()
otherwise(direction)
emit_receive()
end(direction)

workflow = {"WFWorkflowClientVersion": "2600.0", "WFWorkflowMinimumClientVersion": 900,
            "WFWorkflowMinimumClientVersionString": "900",
            "WFWorkflowIcon": {"WFWorkflowIconStartColor": 431817727, "WFWorkflowIconGlyphNumber": 59846},
            "WFWorkflowImportQuestions": [], "WFWorkflowTypes": ["ActionExtension"],
            "WFWorkflowInputContentItemClasses": ["WFFileContentItem", "WFGenericFileContentItem", "WFImageContentItem",
                "WFAVAssetContentItem", "WFPDFContentItem", "WFStringContentItem", "WFURLContentItem",
                "WFRichTextContentItem"], "WFWorkflowHasShortcutInputVariables": True,
            "WFWorkflowActions": A, "WFWorkflowName": "NativeDrop"}

def validate(actions):
    seen, stack = set(), []
    def check(obj):
        if isinstance(obj, dict):
            if obj.get("Type") == "ActionOutput":
                assert obj["OutputUUID"] in seen, obj
            if obj.get("WFSerializationType") == "WFTextTokenString":
                value = obj["Value"]
                offsets = {len(value["string"][:i].encode("utf-16-le")) // 2
                           for i, ch in enumerate(value["string"]) if ch == "\ufffc"}
                assert offsets == {int(re.fullmatch(r"\{(\d+), 1\}", k).group(1))
                                   for k in value["attachmentsByRange"]}, value
            for value in obj.values():
                check(value)
        elif isinstance(obj, list):
            for value in obj:
                check(value)
    for action in actions:
        name = action["WFWorkflowActionIdentifier"]
        params = action["WFWorkflowActionParameters"]
        check(params)
        assert params["UUID"] not in seen
        seen.add(params["UUID"])
        if name.endswith(("conditional", "choosefrommenu")):
            mode, group = params["WFControlFlowMode"], params["GroupingIdentifier"]
            if mode == 0:
                stack.append(group)
            else:
                assert stack[-1] == group
                if mode == 2:
                    stack.pop()
        if name.endswith("text.match"):
            assert "text" in params and "WFInput" not in params
        if name.endswith("text.match.getgroup"):
            assert "matches" in params and params["WFGroupIndex"] in (1, 2)
        if name.endswith("runsshscript"):
            assert params["WFSSHHost"] == tok(var("Host"))
            assert params["WFSSHPassword"] == tok(var("PairKey"))
    assert not stack
    menus = [a["WFWorkflowActionParameters"]["WFMenuItems"] for a in actions
             if a["WFWorkflowActionIdentifier"].endswith("choosefrommenu")
             and a["WFWorkflowActionParameters"]["WFControlFlowMode"] == 0]
    assert menus == [["Vincular equipo", "Cancelar"], ["Enviar", "Recibir"]]
    assert len([a for a in actions if a["WFWorkflowActionIdentifier"].endswith("scanbarcode")]) == 2
    assert PAIR_FILE == "NativeDrop-pair-v7.json"
    assert not any(a["WFWorkflowActionIdentifier"].endswith("file.select") for a in actions)
    assert not any(a["WFWorkflowActionIdentifier"].endswith("showresult") for a in actions)
    notices = [a["WFWorkflowActionParameters"]["WFNotificationActionBody"]
               for a in actions if a["WFWorkflowActionIdentifier"].endswith("notification")]
    assert all(not isinstance(n,str) or n not in ("Enviando…","Recibiendo…","Preparando archivo…","Equipo vinculado.") for n in notices)
    patterns = [a["WFWorkflowActionParameters"].get("WFMatchTextPattern")
                for a in actions if a["WFWorkflowActionIdentifier"].endswith("text.match")]
    assert TEMPORARY_NAME_PATTERN in patterns and OK_PATTERN in patterns
    assert RECEIVE_IMAGE_PATTERN in patterns
    by_action = lambda name: [a["WFWorkflowActionParameters"] for a in actions
                              if a["WFWorkflowActionIdentifier"] == "is.workflow.actions." + name]
    share, = by_action("share")
    receive_image, = by_action("detect.images")[-1:]
    renamed = by_action("setitemname")[-1]
    assert share["WFInput"] == att({"Type": "ActionOutput", "OutputUUID": renamed["UUID"], "OutputName": "Renamed Item"})
    assert receive_image["WFInput"] == share["WFInput"]
    assert any(a["WFInput"] == att({"Type": "ActionOutput", "OutputUUID": receive_image["UUID"], "OutputName": "Images"})
               and a["WFLocalOnly"] for a in by_action("setclipboard"))

    details = [a["WFWorkflowActionParameters"] for a in actions
               if a["WFWorkflowActionIdentifier"].endswith("properties.files")]
    assert {a["WFContentItemPropertyName"] for a in details} == {"Name","File Path"}
    assert all(a["WFFolder"] == att(var("TransferItem")) for a in details)
    # File transfer must pass native content, not a text serialization.
    ssh_actions = [a["WFWorkflowActionParameters"] for a in actions
                   if a["WFWorkflowActionIdentifier"].endswith("runsshscript")]
    upload = [x for x in ssh_actions if isinstance(x["WFSSHScript"], dict)
              and x["WFSSHScript"]["Value"]["string"].startswith("nd-upload ")]
    assert len(upload) == 1
    assert upload[0]["WFInput"] == att(var("TransferItem"))
    assert not any(x["WFSSHScript"] == "nd-send-file" for x in ssh_actions)
    assert sum(a["WFWorkflowActionIdentifier"].endswith("base64encode") for a in actions) == 1

data = plistlib.dumps(workflow, fmt=plistlib.FMT_BINARY, sort_keys=False)
validate(plistlib.loads(data)["WFWorkflowActions"])
target = ROOT / "dist" / "NativeDrop.shortcut"
target.parent.mkdir(exist_ok=True)
target.write_bytes(data)
print(f"{len(A)} actions; binary plist, conditional groups, token ranges and SSH references validated.")
