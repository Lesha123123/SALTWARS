"""Suppress Monte-Carlo salt-and-pepper residuals in unlit cast steel, retain original illustration pixels."""
from PIL import Image, ImageDraw, ImageFilter
import numpy as np
from scipy.ndimage import gaussian_filter
def cast_finish(image):
 im=image.convert('RGB');a=np.asarray(im).astype(np.float32)/255
 y=.25*a[:,:,0]+.6*a[:,:,1]+.15*a[:,:,2];ga=lambda i:gaussian_filter(i,1.30,mode='nearest')
 u=ga(y);v=np.maximum(0,ga(y*y)-u*u);eps=.0007
 ch=[]
 for k in range(3):
  c=a[:,:,k];uc=ga(c);coef=(ga(y*c)-u*uc)/(v+eps);ch.append(ga(coef)*y+ga(uc-coef*u))
 out=np.stack(ch,axis=2);out=np.clip(out*.70+a*.30,0,1)
 dd=Image.fromarray(np.uint8(out*255+.5))
 mask=Image.new('L',im.size,255);d=ImageDraw.Draw(mask)
 # Skip the complete printed area (protected original images & type), except blank side metal.
 for x,y in [(112,395),(690,406),(1268,392)]:
  d.rectangle((x,y-4,x+503,y+418-4),fill=0)
 mask=mask.filter(ImageFilter.GaussianBlur(.85))
 return Image.composite(dd,im,mask).convert('RGBA')
