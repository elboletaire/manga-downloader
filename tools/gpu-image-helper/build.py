"""Run in a Python 3.12 environment with requirements.txt installed."""
import argparse
import importlib.util
import importlib.metadata
from pathlib import Path
import PyInstaller.__main__

parser=argparse.ArgumentParser()
parser.add_argument('--distpath',default='dist')
parser.add_argument('--workpath',default='build/gpu-helper')
args=parser.parse_args()
here=Path(__file__).resolve().parent
codec=Path(importlib.util.find_spec('nvidia.nvimgcodec').origin).parent
dist=importlib.metadata.distribution('nvidia-nvjpeg')
nvjpeg=next(Path(dist.locate_file(p)) for p in dist.files if p.name=='nvjpeg64_13.dll')
options=[str(here/'bridge.py'),'--name','gpu-image-helper','--onedir','--console','--noconfirm',
 '--distpath',args.distpath,'--workpath',args.workpath,'--specpath',args.workpath,
 '--hidden-import','nvidia.nvimgcodec.nvimgcodec_impl','--hidden-import','numpy',
 '--exclude-module','torch','--exclude-module','PIL','--exclude-module','pymupdf']
for source,destination in [(codec/'nvimgcodec_0.dll','nvidia/nvimgcodec'),
 (codec/'extensions/nvjpeg_ext_0.dll','nvidia/nvimgcodec/extensions'),
 (codec/'extensions/opencv_ext_0.dll','nvidia/nvimgcodec/extensions'),
 (nvjpeg,'nvidia/cu13/bin/x86_64')]:
 options+=['--add-binary',str(source)+';'+destination]
PyInstaller.__main__.run(options)
