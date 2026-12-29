import sys, struct
sys.path.insert(0, '/home/hatch/workspace/ecg-desktop/.pylibs')
import pefile
from capstone import Cs, CS_ARCH_X86, CS_MODE_32

path = '/home/hatch/workspace/ecg-desktop/analise-dynamis/Dynamis_ECG.exe'
data = open(path,'rb').read()
pe = pefile.PE(data=data)
base = pe.OPTIONAL_HEADER.ImageBase
print('ImageBase', hex(base), 'size', len(data))
secs=[]
for s in pe.sections:
    secs.append((s.Name.rstrip(b'\0').decode(), s.VirtualAddress, s.Misc_VirtualSize, s.PointerToRawData, s.SizeOfRawData))
    print(secs[-1][0], hex(s.VirtualAddress), hex(s.Misc_VirtualSize), hex(s.PointerToRawData), hex(s.SizeOfRawData))

def off2va(off):
    for name,va,vs,rp,rs in secs:
        if rp <= off < rp+rs:
            return base+va+(off-rp)
    return None

targets = ['OpenCommDump','BestReplyStr','ValidAttempts','LigaPIC','LocateAndTestHardware','StopHardwareECGStream','br460800','TicksSince','ReplyStr','HW_Cardios','fLastRxGTC','OpenComm']
for t in targets:
    for enc in ('ascii','utf-16-le'):
        needle = t.encode(enc)
        idx = 0; hits=[]
        while True:
            i = data.find(needle, idx)
            if i<0: break
            hits.append(i); idx=i+1
        for i in hits[:6]:
            # Delphi string: length dword before (unicode) or byte before (ansi)
            print(f'{t} [{enc}] off={hex(i)} va={hex(off2va(i) or 0)} pre={data[max(0,i-8):i].hex()}')
