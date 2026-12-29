import sys, struct
sys.path.insert(0, '/home/hatch/workspace/ecg-desktop/.pylibs')
from capstone import Cs, CS_ARCH_X86, CS_MODE_32
data = open('/home/hatch/workspace/ecg-desktop/analise-dynamis/Dynamis_ECG.exe','rb').read()
base=0x400000
# .text raw 0x400 size 0xce3a00, va base+0x1000
text=data[0x400:0x400+0xce3a00]
def va2off(va): return va-base-0x1000+0x400
def off2va(off): return off-0x400+0x1000+base

vas = {
 'OpenCommDump':0xd4cf48,'BestReplyStr':0xd4cea0,'ValidAttempts':0xd4ce54,
 'TicksSince':0xd4cdf0,'LocateLog':0xd4ddf0,'LigaPICmsg':0xd4de1c,
}
for name,va in vas.items():
    needle=struct.pack('<I',va); idx=0; hits=[]
    while True:
        i=text.find(needle,idx)
        if i<0: break
        hits.append(off2va(i)); idx=i+1
    print(name, hex(va), 'xrefs', [hex(h) for h in hits])

# disassemble around OpenCommDump xref
md=Cs(CS_ARCH_X86,CS_MODE_32)
def dis(va_start, length):
    off=va2off(va_start)
    for ins in md.disasm(data[off:off+length], va_start):
        print(f'{ins.address:08x}  {ins.mnemonic:8} {ins.op_str}')
if len(sys.argv)>2:
    dis(int(sys.argv[1],16), int(sys.argv[2]))
