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
def post(base,op,values=None):
    u=add('url',WFURLActionURL=tok((base,'Text'),'/'+op))
    params={'WFURL':att(u,'URL'),'WFHTTPMethod':'POST'}
    if values:
        items=[]
        for k,v in values.items():
            items.append({'WFItemType':0,'WFKey':tok(k),'WFValue':tok(v)})
        params.update(WFHTTPBodyType='JSON',WFJSONValues={'WFSerializationType':'WFDictionaryFieldValue','Value':{'WFDictionaryFieldValueItems':items}})
    r=add('downloadurl',**params)
    return add('detect.dictionary',WFInput=att(r,'Contents of URL'))
def read_pair():
    f=add('documentpicker.open',WFFilePickerMode='File',WFGetFilePath='NativeDrop-pair.txt',WFShowFilePicker=False,WFGetFileErrorIfNotFound=True)
    return text((f,'File'))
def save_pair(u):
    f=add('setitemname',WFInput=att(u,'Text'),WFName='NativeDrop-pair.txt',WFDontIncludeFileExtension=True)
    add('documentpicker.save',WFInput=att(f,'Renamed Item'),WFAskWhereToSave=False,WFSaveFileOverwrite=True,WFFileDestinationPath='NativeDrop-pair.txt')
add('comment',WFCommentActionText='NativeDrop v0.1.0-alpha. Solo red privada de confianza: HTTP sin cifrar. Empareja con el QR de tu propio PC. El código se guarda en la carpeta Shortcuts; no compartas ese archivo.')
menu='choosefrommenu';group=uid();titles=['Vincular PC','Enviar texto','Recibir texto','Enviar archivo','Recibir archivo']
add(menu,GroupingIdentifier=group,WFControlFlowMode=0,WFMenuPrompt='NativeDrop',WFMenuItems=titles)
def branch(i):add(menu,GroupingIdentifier=group,WFControlFlowMode=1,WFMenuItemTitle=titles[i])
branch(0)
qr=add('scanbarcode');base=text((qr,'QR/Barcode'));m=add('text.match',WFMatchTextPattern=r'^http://(?:10(?:\.[0-9]{1,3}){3}|192\.168(?:\.[0-9]{1,3}){2}|172\.(?:1[6-9]|2[0-9]|3[01])(?:\.[0-9]{1,3}){2}):47831/v1/[0-9a-f]{32}$',WFInput=att(base,'Text'));safe=text((m,'Matches'));d=post(safe,'ping');save_pair(safe);show('PC vinculado. Vuelve a ejecutar NativeDrop para transferir.')
branch(1)
c=add('getclipboard');t=text((c,'Clipboard'));base=read_pair();d=post(base,'send-text',{'text':(t,'Text')});v=dictget(d,'message');show((v,'Dictionary Value'))
branch(2)
base=read_pair();d=post(base,'receive-text');v=dictget(d,'text');t=text((v,'Dictionary Value'));add('setclipboard',WFInput=att(t,'Text'),WFLocalOnly=True);show('Texto listo para pegar.')
branch(3)
c=add('getclipboard');n=add('getitemname',WFInput=att(c,'Clipboard'));b=b64(c,'Clipboard');base=read_pair();d=post(base,'send-file',{'name':(n,'Name'),'data':(b,'Base64 Encoded')});v=dictget(d,'message');show((v,'Dictionary Value'))
branch(4)
base=read_pair();d=post(base,'receive-file');n=dictget(d,'name');v=dictget(d,'data');b=b64(v,'Dictionary Value','Decode');f=add('setitemname',WFInput=att(b,'Base64 Encoded'),WFName=tok((n,'Dictionary Value')),WFDontIncludeFileExtension=True);add('setclipboard',WFInput=att(f,'Renamed Item'),WFLocalOnly=True);add('documentpicker.save',WFInput=att(f,'Renamed Item'),WFAskWhereToSave=True);show('Archivo recibido. Comprueba el portapapeles o la copia guardada.')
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
