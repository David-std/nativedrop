"""Build the NativeDrop iOS workflow. Apple signing and runtime testing are separate."""
import pathlib
import plistlib
import re
import uuid

ROOT = pathlib.Path(__file__).resolve().parent.parent
PAIR_FILE = "NativeDrop-pair-v6.json"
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

def complete(message):
    # Let iOS present its own completion indicator; vibrate only on success.
    add("vibrate")

def fail(message):
    notify(message)
    add("exit")

def read_pair():
    return out(add("documentpicker.open", WFFile=SHORTCUTS_FOLDER,
                   WFGetFilePath=PAIR_FILE, WFShowFilePicker=False,
                   WFFileErrorIfNotFound=False), "File")

def count(ref, mode="Items"):
    return out(add("count", Input=att(ref), WFInput=att(ref), WFCountType=mode), "Count")

def finish_send(reply):
    result = text(key(reply, "ok"))
    msg = text(key(reply, "message"))
    g = begin(result, 4, "true")
    complete(msg)
    otherwise(g)
    # Some locales coerce booleans to 1/0 instead of true/false.
    f = begin(result, 4, "1")
    complete(msg)
    otherwise(f)
    show(msg)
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
    return text(out(add("properties.files", WFInput=att(ref),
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

def file_name(ref):
    # Get Name keeps the extension on native shared/selected files.
    # Only try the additional file property when the provider returned a
    # temporary clipboard name. Never fabricate an original filename.
    setvar("TransferName", item_name(ref))
    synthetic = begin(temporary_name(var("TransferName")), 100)
    detail = file_detail(ref, "Name")
    present = begin(detail, 100)
    meaningful = begin(temporary_name(detail), 101)
    setvar("TransferName", detail)
    extension = file_detail(ref, "File Extension")
    has_extension = begin(extension, 100)
    suffix = text(".", extension)
    already = begin(var("TransferName"), 9, suffix)
    otherwise(already)
    setvar("TransferName", text(var("TransferName"), suffix))
    end(already)
    end(has_extension)
    end(meaningful)
    end(present)
    end(synthetic)
    return var("TransferName")



add("comment", WFCommentActionText="NativeDrop. Conecta ambos dispositivos a tu red privada. "
    "Verifica la identidad SSH en Windows si iOS te lo solicita. "
    "Para volver a vincular, elimina NativeDrop-pair-v6.json de la carpeta Shortcuts en Archivos.")

# Work with explicit text from the QR or stored file rather than dictionary
# coercion through a named variable. Match the complete Windows JSON payload.
saved = read_pair()
g = begin(saved, 100)
setvar("PairingText", text(saved))
otherwise(g)
qr = out(add("scanbarcode"), "QR/Bar Code")
qr_text = text(qr)
require(qr_text, "No se pudo leer el QR. Escanea el código de NativeDrop en Windows.")
setvar("PairingText", qr_text)
end(g)

octet = r"(?:25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])"
private_ip = (r"(?:10\." + octet + r"\." + octet + r"\." + octet
              + r"|192\.168\." + octet + r"\." + octet
              + r"|172\.(?:1[6-9]|2[0-9]|3[01])\." + octet + r"\." + octet + r")")
pair_pattern = (r'^\s*\{\s*"h"\s*:\s*"(' + private_ip
                + r')"\s*,\s*"k"\s*:\s*"([0-9a-f]{32})"\s*\}\s*$')
# Test both valid and invalid payloads before emitting the Shortcuts actions.
sample_key = "0123456789abcdef" * 2
for ip in ("10.0.0.1", "172.16.0.1", "172.31.255.254", "192.168.1.254"):
    example = '{"h":"' + ip + '","k":"' + sample_key + '"}'
    assert re.fullmatch(pair_pattern, example).groups() == (ip, sample_key)
for ip in ("8.8.8.8", "127.0.0.1", "192.168.1.256", "172.32.0.1", "192.168.1.1:22", ""):
    assert re.fullmatch(pair_pattern, '{"h":"' + ip + '","k":"' + sample_key + '"}') is None
assert re.fullmatch(pair_pattern, '{"h":"192.168.1.1","k":"bad"}') is None
assert re.fullmatch(pair_pattern, '{"h":"192.168.1.1","k":"' + sample_key + '","extra":1}') is None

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

g = begin(saved, 101)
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
end(g)

# Native share sheet passes the actual file with its metadata. No menu is
# needed when the user explicitly shares a file to NativeDrop.
shared_input = {"Type": "ExtensionInput"}
shared = begin(shared_input, 100)
setvar("TransferItem", shared_input)
setvar("Direction", text("send"))
otherwise(shared)
group = uid()
menu = "choosefrommenu"
titles = ["Enviar", "Recibir"]
add(menu, GroupingIdentifier=group, WFControlFlowMode=0, WFMenuPrompt="NativeDrop", WFMenuItems=titles)
add(menu, GroupingIdentifier=group, WFControlFlowMode=1, WFMenuItemTitle=titles[0])
setvar("TransferItem", out(add("getclipboard"), "Clipboard"))
setvar("Direction", text("send"))
add(menu, GroupingIdentifier=group, WFControlFlowMode=1, WFMenuItemTitle=titles[1])
setvar("Direction", text("receive"))
add(menu, GroupingIdentifier=group, WFControlFlowMode=2)
end(shared)

direction = begin(var("Direction"), 4, "send")
clip = var("TransferItem")
has_clip = begin(clip, 100)
multiple = begin(count(clip), 2, 1)
notify("Copia o comparte un solo elemento para enviar.")
otherwise(multiple)
# Compare against runtime-generated type names, independent of device language.
clip_type = kind(clip)
plain_type = kind(text("NativeDrop"))
url_type = kind(out(add("url", WFURLActionURL="https://example.invalid/"), "URL"))
setvar("SendKind", text("file"))
for known in (plain_type, url_type):
    g = begin(clip_type, 4, known)
    setvar("SendKind", text("text"))
    end(g)
g = begin(var("SendKind"), 4, "text")
notify("Enviando…")
reply = ssh("nd-send-text", text(clip))
finish_send(reply)
otherwise(g)
filename = file_name(clip)
# iOS may have erased the name when copying. Offer the original file picker
# only in this case; normal files still transfer without a second menu.
lost_name = begin(temporary_name(filename), 100)
choice = uid()
options = ["Seleccionar archivo original", "Enviar copia"]
add(menu, GroupingIdentifier=choice, WFControlFlowMode=0,
    WFMenuPrompt="iOS no conservó el nombre original.", WFMenuItems=options)
add(menu, GroupingIdentifier=choice, WFControlFlowMode=1, WFMenuItemTitle=options[0])
selected = out(add("file.select", WFPickingMode="Files", SelectMultiple=False), "File")
require(selected, "No se seleccionó ningún archivo.")
setvar("TransferItem", selected)
setvar("TransferName", item_name(selected))
add(menu, GroupingIdentifier=choice, WFControlFlowMode=1, WFMenuItemTitle=options[1])
add("comment", WFCommentActionText="Conservar los bytes copiados y recuperar la extensión en Windows.")
add(menu, GroupingIdentifier=choice, WFControlFlowMode=2)
end(lost_name)
has_name = begin(filename, 100)
notify("Enviando…")
digest = text(sha256(clip))
require_match(digest, r"^[0-9A-Fa-f]{64}$",
              "No se pudo comprobar el archivo. Intenta compartirlo desde Archivos.")
name_token = filename_token(text(filename))
# File data goes straight into SSH stdin, with no Text/Base64 conversion.
reply = ssh(tok("nd-upload ", digest, " ", name_token), clip)
finish_send(reply)
otherwise(has_name)
notify("No se pudo identificar el archivo. Prueba compartirlo desde Archivos.")
end(has_name)
end(g)
end(multiple)
otherwise(has_clip)
notify("No se detectó ningún elemento para enviar.")
end(has_clip)

otherwise(direction)
notify("Recibiendo…")
reply = ssh("nd-receive-info")
received_kind = text(key(reply, "kind"))
g = begin(received_kind, 4, "text")
content = text(key(reply, "text"))
add("setclipboard", WFInput=att(content), WFLocalOnly=True)
complete("Texto listo para pegar.")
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
add("setclipboard", WFInput=att(renamed), WFLocalOnly=True)
complete("Archivo recibido. Pégalo en una aplicación compatible.")
otherwise(intact)
notify("El archivo no llegó íntegro. Intenta recibirlo nuevamente.")
end(intact)
otherwise(f)
notify(key(reply, "message"))
end(f)
end(g)
end(direction)

workflow = {"WFWorkflowClientVersion": "2600.0", "WFWorkflowMinimumClientVersion": 900,
            "WFWorkflowMinimumClientVersionString": "900",
            "WFWorkflowIcon": {"WFWorkflowIconStartColor": 4282601983, "WFWorkflowIconGlyphNumber": 59511},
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
    assert menus == [["Enviar", "Recibir"], ["Seleccionar archivo original", "Enviar copia"]]
    assert sum(a["WFWorkflowActionIdentifier"].endswith("file.select") for a in actions) == 1
    patterns = [a["WFWorkflowActionParameters"].get("WFMatchTextPattern")
                for a in actions if a["WFWorkflowActionIdentifier"].endswith("text.match")]
    assert TEMPORARY_NAME_PATTERN in patterns
    assert re.search(TEMPORARY_NAME_PATTERN, "Clipboard dic 14, 2026, 2.20 a.m.")
    assert not re.search(TEMPORARY_NAME_PATTERN, "Proyecto final.zip")
    assert any(a["WFWorkflowActionIdentifier"].endswith("properties.files")
               and a["WFWorkflowActionParameters"]["WFContentItemPropertyName"] == "Name"
               for a in actions)
    # File transfer must pass native content, not a text serialization.
    ssh_actions = [a["WFWorkflowActionParameters"] for a in actions
                   if a["WFWorkflowActionIdentifier"].endswith("runsshscript")]
    upload = [x for x in ssh_actions if isinstance(x["WFSSHScript"], dict)
              and x["WFSSHScript"]["Value"]["string"].startswith("nd-upload ")]
    assert len(upload) == 1 and upload[0]["WFInput"] == att(var("TransferItem"))
    assert not any(x["WFSSHScript"] == "nd-send-file" for x in ssh_actions)
    assert sum(a["WFWorkflowActionIdentifier"].endswith("base64encode") for a in actions) == 1

data = plistlib.dumps(workflow, fmt=plistlib.FMT_BINARY, sort_keys=False)
validate(plistlib.loads(data)["WFWorkflowActions"])
target = ROOT / "dist" / "NativeDrop.shortcut"
target.parent.mkdir(exist_ok=True)
target.write_bytes(data)
print(f"{len(A)} actions; binary plist, conditional groups, token ranges and SSH references validated.")
