import sys,struct
sys.path.insert(0,'../.pylibs')
import pefile
from capstone import *
class Exe:
    def __init__(s,fn):
        s.fn=fn; s.pe=pefile.PE(fn); s.data=open(fn,'rb').read(); s.base=s.pe.OPTIONAL_HEADER.ImageBase
        s.md=Cs(CS_ARCH_X86,CS_MODE_32); s.md.detail=False
        s.imports={}
        for e in s.pe.DIRECTORY_ENTRY_IMPORT:
            for i in e.imports:
                s.imports[i.address]=(i.name.decode() if i.name else f"{e.dll.decode()}!ord{i.ordinal}")
    def va2off(s,va):
        rva=va-s.base
        for sec in s.pe.sections:
            if sec.VirtualAddress<=rva<sec.VirtualAddress+max(sec.Misc_VirtualSize,sec.SizeOfRawData):
                return sec.PointerToRawData+(rva-sec.VirtualAddress)
        return None
    def read(s,va,n):
        o=s.va2off(va); return s.data[o:o+n]
    def dis(s,va,n):
        code=s.read(va,n)
        for ins in s.md.disasm(code,va):
            extra=''
            # call dword ptr [addr]
            if ins.mnemonic=='call' and ins.op_str.startswith('dword ptr [0x'):
                a=int(ins.op_str.split('[0x')[1].rstrip(']'),16)
                if a in s.imports: extra='  ; '+s.imports[a]
            print(f"{ins.address:08x}  {ins.bytes.hex():<24} {ins.mnemonic} {ins.op_str}{extra}")
    def xrefs(s,addr):
        pat=b'\xff\x15'+struct.pack('<I',addr); out=[]
        text=[sec for sec in s.pe.sections if sec.Name.startswith(b'.text')][0]
        blob=s.data[text.PointerToRawData:text.PointerToRawData+text.SizeOfRawData]
        i=0
        while True:
            i=blob.find(pat,i)
            if i<0: break
            out.append(s.base+text.VirtualAddress+i); i+=1
        return out
    def str_at(s,va):
        o=s.va2off(va); e=s.data.find(b'\0',o); return s.data[o:e]
if __name__=='__main__':
    ex=Exe(sys.argv[1])
    if sys.argv[2]=='xrefs':
        for name,addr in [(v,k) for k,v in ex.imports.items()]:
            xs=ex.xrefs(addr)
            if xs: print(name,hex(addr),[hex(x) for x in xs])
    elif sys.argv[2]=='dis':
        ex.dis(int(sys.argv[3],16),int(sys.argv[4],16))
