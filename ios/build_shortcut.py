import plistlib, uuid, pathlib
P=pathlib.Path(__file__).parent
A=[]
def uid(): return str(uuid.uuid4()).upper()
def add(name,**p):
    p.setdefault('UUID',uid()); A.append({'WFWorkflowActionIdentifier':'is.workflow.actions.'+name,'WFWorkflowActionParameters':p}); return p['UUID']
def output(u,n): return {'Type':'ActionOutput','OutputUUID':u,'OutputName':n}
def att(u,n): return {'WFSerializationType':'WFTextTokenAttachment','Value':output(u,n)}
def tok(*pieces):
    s=''; d={}
    for p in pieces:
        if isinstance(p,tuple):
            d['{%d, 1}'%(len(s.encode('utf-16-le'))//2)]=output(*p);s+='\ufffc'
        else:s+=p
    return {'WFSerializationType':'WFTextTokenString','Value':{'string':s,'attachmentsByRange':d}}
def text(*p):return add('gettext',WFTextActionText=tok(*p) if len(p)>1 or isinstance(p[0],tuple) else p[0])
def b64(u,n,mode='Encode'):return add('base64encode',WFInput=att(u,n),WFEncodeMode=mode,WFBase64LineBreakMode='None')
def show(*p):add('showresult',Text=tok(*p) if len(p)>1 or isinstance(p[0],tuple) else p[0])
def dictget(d,k):return add('getvalueforkey',WFInput=att(d,'Dictionary'),WFGetDictionaryValueType='Value',WFDictionaryKey=k)
# Unsigned prototype. iOS must be tested after signing on macOS.
def ssh_call(base,op,stdin=None):
    d=add('detect.dictionary',WFInput=att(base,'Text'))
    h=dictget(d,'h')
    k=dictget(d,'k')
    hm=add('text.match',WFMatchTextPattern=r'^(?:10(?:\.[0-9]{1,3}){3}|192\.168(?:\.[0-9]{1,3}){2}|172\.(?:1[6-9]|2[0-9]|3[01])(?:\.[0-9]{1,3}){2})$',WFInput=att(h,'Dictionary Value'))
    km=add('text.match',WFMatchTextPattern=r'^[0-9a-f]{32}$',WFInput=att(k,'Dictionary Value'))
    h=text((hm,'Matches'));k=text((km,'Matches'))
    if stdin is None: stdin=text('')
    r=add('runsshscript',WFSSHHost=tok((h,'Text')),WFSSHPort='47831',WFSSHUser='nativedrop',WFSSHAuthenticationType='Password',WFSSHPassword=tok((k,'Text')),WFSSHScript='nd-'+op,WFInput=att(stdin,'Text'))
    return add('detect.dictionary',WFInput=att(r,'Shell Script Result'))
def read_pair():
    f=add('documentpicker.open',WFFilePickerMode='File',WFGetFilePath='NativeDrop-pair-v3.txt',WFShowFilePicker=False,WFGetFileErrorIfNotFound=True)
    return text((f,'File'))
def save_pair(u):
    f=add('setitemname',WFInput=att(u,'Text'),WFName='NativeDrop-pair-v3.txt',WFDontIncludeFileExtension=True)
    add('documentpicker.save',WFInput=att(f,'Renamed Item'),WFAskWhereToSave=False,WFSaveFileOverwrite=True,WFFileDestinationPath='NativeDrop-pair-v3.txt')
add('comment',WFCommentActionText='NativeDrop v0.3.0 alpha. Conecta ambos dispositivos a tu red privada. Vincula escaneando el QR de tu PC. Si iOS solicita confirmar la identidad SSH, verifica que coincida en NativeDrop. No compartas el QR ni el archivo de vinculación.')
menu='choosefrommenu';group=uid();titles=['Vincular PC','Enviar texto','Recibir texto','Enviar archivo','Recibir archivo']
add(menu,GroupingIdentifier=group,WFControlFlowMode=0,WFMenuPrompt='NativeDrop',WFMenuItems=titles)
def branch(i):add(menu,GroupingIdentifier=group,WFControlFlowMode=1,WFMenuItemTitle=titles[i])
branch(0)
qr=add('scanbarcode');base=text((qr,'QR/Barcode'));d=ssh_call(base,'ping');save_pair(base);show('PC vinculada. Vuelve a ejecutar NativeDrop para transferir.')
branch(1)
c=add('getclipboard');t=text((c,'Clipboard'));base=read_pair();d=ssh_call(base,'send-text',t);v=dictget(d,'message');show((v,'Dictionary Value'))
branch(2)
base=read_pair();d=ssh_call(base,'receive-text');v=dictget(d,'text');t=text((v,'Dictionary Value'));add('setclipboard',WFInput=att(t,'Text'),WFLocalOnly=True);show('Texto listo para pegar.')
branch(3)
c=add('getclipboard');n=add('getitemname',WFInput=att(c,'Clipboard'));b=b64(c,'Clipboard');payload=text((n,'Name'),'\n',(b,'Base64 Encoded'));base=read_pair();d=ssh_call(base,'send-file',payload);v=dictget(d,'message');show((v,'Dictionary Value'))
branch(4)
base=read_pair();d=ssh_call(base,'receive-file');n=dictget(d,'name');v=dictget(d,'data');b=b64(v,'Dictionary Value','Decode');f=add('setitemname',WFInput=att(b,'Base64 Encoded'),WFName=tok((n,'Dictionary Value')),WFDontIncludeFileExtension=True);add('setclipboard',WFInput=att(f,'Renamed Item'),WFLocalOnly=True);add('documentpicker.save',WFInput=att(f,'Renamed Item'),WFAskWhereToSave=True);show('Archivo recibido. Comprueba el portapapeles o la copia guardada.')
add(menu,GroupingIdentifier=group,WFControlFlowMode=2)
workflow={'WFWorkflowClientVersion':'2600.0','WFWorkflowMinimumClientVersion':900,'WFWorkflowMinimumClientVersionString':'900','WFWorkflowIcon':{'WFWorkflowIconStartColor':4282601983,'WFWorkflowIconGlyphNumber':59511},'WFWorkflowImportQuestions':[],'WFWorkflowTypes':[],'WFWorkflowInputContentItemClasses':[],'WFWorkflowHasShortcutInputVariables':False,'WFWorkflowActions':A,'WFWorkflowName':'NativeDrop'}
p=P.parent/'dist'/'NativeDrop.shortcut';p.parent.mkdir(exist_ok=True);p.write_bytes(plistlib.dumps(workflow,fmt=plistlib.FMT_BINARY,sort_keys=False))
seen=set()
def check(x):
    if isinstance(x,dict):
        if x.get('Type')=='ActionOutput':assert x['OutputUUID'] in seen,x
        for v in x.values():check(v)
    elif isinstance(x,list):
        for v in x:check(v)
for action in plistlib.loads(p.read_bytes())['WFWorkflowActions']:
    params=action['WFWorkflowActionParameters'];check(params);seen.add(params['UUID'])
assert len(seen)==len(A)
print(f'{len(A)} actions; binary plist and references validated.')
