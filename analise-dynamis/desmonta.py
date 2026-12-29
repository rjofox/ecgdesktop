import sys
sys.path.insert(0, '/home/hatch/workspace/ecg-desktop/.pylibs')
from capstone import Cs, CS_ARCH_X86, CS_MODE_32
data = open('/home/hatch/workspace/ecg-desktop/analise-dynamis/Dynamis_ECG.exe','rb').read()
base=0x400000
def va2off(va): return va-base-0x1000+0x400
md=Cs(CS_ARCH_X86,CS_MODE_32); md.skipdata=True
va=int(sys.argv[1],16); length=int(sys.argv[2],16)
off=va2off(va)
for ins in md.disasm(data[off:off+length],va):
    print(f'{ins.address:08x}  {ins.bytes.hex():24} {ins.mnemonic:8} {ins.op_str}')
