import sys, struct, re
sys.path.insert(0,'/home/hatch/workspace/ecg-desktop/.pylibs')
import pefile
from capstone import Cs, CS_ARCH_X86, CS_MODE_32
path='/home/hatch/workspace/ecg-desktop/analise-dynamis/Dynamis_ECG.exe'
data=open(path,'rb').read()
pe=pefile.PE(data=data); base=pe.OPTIONAL_HEADER.ImageBase
secs=[(s.Name.rstrip(b'\0').decode(),base+s.VirtualAddress,s.Misc_VirtualSize,s.PointerToRawData,s.SizeOfRawData) for s in pe.sections]
def va2off(va):
    for n,v,vs,rp,rs in secs:
        if v<=va<v+rs: return rp+(va-v)
    return None
def off2va(off):
    for n,v,vs,rp,rs in secs:
        if rp<=off<rp+rs: return v+(off-rp)
    return None
md=Cs(CS_ARCH_X86,CS_MODE_32); md.skipdata=True
def dis(va,length):
    off=va2off(va); out=[]
    for ins in md.disasm(data[off:off+length],va):
        out.append(f'{ins.address:08x}  {ins.bytes.hex():24} {ins.mnemonic:8} {ins.op_str}')
    return out
def xrefs(va):
    needle=struct.pack('<I',va); idx=0; hits=[]
    # search only .text raw
    t=[s for s in secs if s[0]=='.text'][0]
    seg=data[t[3]:t[3]+t[4]]
    while True:
        i=seg.find(needle,idx)
        if i<0: break
        hits.append(t[1]+i); idx=i+1
    return hits
def callers(target):
    # E8 rel32
    hits=[]
    t=[s for s in secs if s[0]=='.text'][0]
    seg=data[t[3]:t[3]+t[4]]
    for i in range(len(seg)-5):
        if seg[i]==0xe8:
            rel=struct.unpack('<i',seg[i+1:i+5])[0]
            if t[1]+i+5+rel==target: hits.append(t[1]+i)
    return hits
def strings_in(va,length,minlen=4):
    off=va2off(va); seg=data[off:off+length]; out=[]
    for m in re.finditer(rb'(?:[\x20-\x7e]\x00){%d,}'%minlen,seg):
        out.append((va+m.start(),m.group().decode('utf-16-le')))
    for m in re.finditer(rb'[\x20-\x7e]{%d,}'%minlen,seg):
        # skip if part of utf16 (preceded/followed by \0 pattern handled roughly)
        out.append((va+m.start(),'[ascii] '+m.group().decode()))
    return sorted(out)
if __name__=='__main__':
    print(secs)
