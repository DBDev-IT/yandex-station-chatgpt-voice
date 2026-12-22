#include <stdint.h>
#include <stdlib.h>
#include <math.h>
#include <string.h>

// 20 ms frames, 16 kHz. Each template is a sequence of normalized
// log-band energies. No waveform is retained by the detector.
enum { B=16, F=320, M=48, N=10, K=80 };
typedef struct {
  int len;
  float ref[M][B], cost[3][M+1], last[M+1];
} exemplar;
typedef struct {
  exemplar ex[N];
  unsigned long frame;
  float coeff[K], window[F];
} matcher;

void ii_features(const int16_t *pcm, float *out, const float *coeff, const float *window) {
  const int edge[B+1]={0,2,4,6,8,11,14,17,21,25,30,36,43,51,60,70,80};
  float x[F], energy=0;
  for(int j=0;j<F;j++) {
    float v=pcm[j];
    energy+=v*v;
    x[j]=(v-(j?0.93f*pcm[j-1]:v))*window[j];
  }
  memset(out,0,sizeof(float)*B);
  if(energy<F*2.0f) return;
  float total=0;
  for(int b=0;b<B;b++){
    for(int k=edge[b];k<edge[b+1];k++){
      float a=0,c=0;
      for(int j=0;j<F;j++) {
        float z=x[j]+coeff[k]*a-c;
        c=a;a=z;
      }
      out[b]+=fmaxf(0,a*a+c*c-coeff[k]*a*c);
    }
    out[b]/=(edge[b+1]-edge[b]);
    total+=out[b];
  }
  float mean=0,norm=0;
  for(int i=0;i<B;i++) {
    out[i]=logf(out[i]+total*0.00015f+0.001f);
    mean+=out[i]/B;
  }
  for(int i=0;i<B;i++){out[i]-=mean;norm+=out[i]*out[i];}
  float scale=1/sqrtf(norm+0.01f);
  for(int i=0;i<B;i++) out[i]*=scale;
}

void *ii_open(const uint8_t *data, size_t size) {
  if(size!=4+N*(1+B*M)||memcmp(data,"II01",4)) return NULL;
  matcher *s=calloc(1,sizeof(*s));
  if(!s) return NULL;
  data+=4;
  for(int i=0;i<N;i++){
    exemplar *t=s->ex+i;
    t->len=*data++;
    if(t->len<18||t->len>M){free(s);return NULL;}
    for(int j=0;j<M;j++)
      for(int b=0;b<B;b++) t->ref[j][b]=((int)*data++-128)/120.0f;
    for(int r=0;r<3;r++) for(int j=1;j<=M;j++)t->cost[r][j]=10000;
  }
  for(int k=0;k<K;k++) s->coeff[k]=2*cosf(6.283185307f*(150+90*k)/16000);
  for(int j=0;j<F;j++) s->window[j]=0.5f-0.5f*cosf(6.283185307f*j/(F-1));
  return s;
}
void ii_train(void *ptr,const int16_t *pcm,float *out) {
  matcher *s=ptr;
  ii_features(pcm,out,s->coeff,s->window);
}

float ii_feed(void *ptr,const int16_t *pcm) {
  matcher *s=ptr;
  float vec[B], best[3]={10,10,10};
  ii_train(s,pcm,vec);
  // Also compare a raised spectral envelope, using the existing templates.
  float shifted[B], norm=0, mean=0;
  for(int k=0;k<B;k++){
    float pos=fminf(B-1,k+0.28f+0.085f*k);
    int lo=(int)pos, hi=lo==B-1?lo:lo+1;
    shifted[k]=vec[lo]+(pos-lo)*(vec[hi]-vec[lo]);
    mean+=shifted[k]/B;
  }
  for(int k=0;k<B;k++){
    shifted[k]-=mean;
    norm+=shifted[k]*shifted[k];
  }
  float scale=1/sqrtf(norm+0.01f);
  for(int k=0;k<B;k++) shifted[k]*=scale;
  int r=s->frame++%3;
  for(int i=0;i<N;i++){
    exemplar *t=s->ex+i;
    float *row=t->cost[r], *prev=t->cost[(r+2)%3], *older=t->cost[(r+1)%3];
    float left=0;
    for(int j=1;j<=t->len;j++){
      float d=1, alt=1.07f;
      for(int k=0;k<B;k++){
        d-=vec[k]*t->ref[j-1][k];
        alt-=shifted[k]*t->ref[j-1][k];
      }
      d=fminf(d,alt);
      d=fmaxf(0,d);
      float v=prev[j-1]+d;
      if(j>=2) v=fminf(v,prev[j-2]+left+d+0.08f);
      if(s->frame>=2) v=fminf(v,older[j-1]+(t->last[j]+d)*0.5f+0.08f);
      row[j]=v;
      left=t->last[j]=d;
    }
    float score=row[t->len]/t->len + 0.15f*fminf(t->last[t->len-1],t->last[t->len-2]);
    for(int k=0;k<3;k++) if(score<best[k]){
      float tmp=score; score=best[k]; best[k]=tmp;
    }
  }
  return (2*best[0]+best[1]+best[2])/4;
}
