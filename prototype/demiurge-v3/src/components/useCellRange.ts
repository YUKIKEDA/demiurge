import {useRef, useState} from 'react';
import type {AgGridReact} from 'ag-grid-react';
import {message} from 'antd';
import {useDemiurge} from '../domain/store';

type Point={r:number;c:number};
type Range={start:Point;end:Point};
const writable=['title','stakeholder','userAction','systemBehavior'] as const;
type Patch=Partial<Record<typeof writable[number],string>>;

export function useCellRange<T extends {id:string;isSimulated:boolean}>(grid:React.RefObject<AgGridReact<T>|null>) {
  const store=useDemiurge();
  const active=useRef<Range|null>(null);
  const [label,setLabel]=useState('');
  const api=()=>grid.current!.api;
  const columns=()=>api().getAllDisplayedColumns().filter(c=>c.getColDef().field);
  function point(target:EventTarget){
    const cell=(target as HTMLElement).closest('.ag-cell');
    const row=cell?.closest('[row-index]');
    if(!row || !cell)return;
    const c=columns().findIndex(col=>col.getColId()===cell.getAttribute('col-id'));
    if(c>=0)return {r:Number(row.getAttribute('row-index')),c};
  }
  function bounds({start:a,end:b}:Range){
    return [Math.min(a.r,b.r),Math.max(a.r,b.r),Math.min(a.c,b.c),Math.max(a.c,b.c)];
  }
  function mark(start:Point,end:Point){
    active.current={start,end};
    const [top,bottom,left,right]=bounds(active.current);
    setLabel((bottom-top+1)+'行 × '+(right-left+1)+'列');
    api().refreshCells({force:true});
  }
  function reset(){if(active.current){active.current=null;setLabel('');api().refreshCells({force:true})}}
  const selected=(r:number|null,id:string)=>{
    if(!active.current||r===null)return false;
    const [t,b,l,h]=bounds(active.current);
    if(r<t||r>b)return false;
    const c=columns().findIndex(x=>x.getColId()===id);
    return c>=l&&c<=h;
  };
  function editing(target:EventTarget){return !!(target as Element).closest('input,textarea,select,[contenteditable=true],.ag-cell-inline-editing')}
  const events:React.HTMLAttributes<HTMLDivElement>={
    onMouseDownCapture(e){
      if(editing(e.target)||e.button!==0)return;
      const p=point(e.target);
      if(p)mark(e.shiftKey&&active.current?active.current.start:p,p);
    },
    onMouseOverCapture(e){
      if(e.buttons!==1||!active.current||editing(e.target))return;
      const p=point(e.target);
      if(p)mark(active.current.start,p);
    },
    onKeyDownCapture(e){
      if(editing(e.target))return;
      const p=point(e.target);
      if(!p)return;
      if(e.key==='Escape'){reset();return}
      if(!e.key.startsWith('Arrow')||!e.shiftKey){if(['Tab','Enter'].includes(e.key)||e.key.startsWith('Arrow'))reset();return}
      e.preventDefault();e.stopPropagation();
      const {start,end}=active.current??{start:p,end:p};
      const cols=columns();
      const r=Math.min(api().getDisplayedRowCount()-1,Math.max(0,end.r+Number(e.key==='ArrowDown')-Number(e.key==='ArrowUp')));
      const c=Math.min(cols.length-1,Math.max(0,end.c+Number(e.key==='ArrowRight')-Number(e.key==='ArrowLeft')));
      mark(start,{r,c});
      api().ensureIndexVisible(r);api().ensureColumnVisible(cols[c]);
    },
    onCopyCapture(e){
      if(editing(e.target))return;
      const p=point(e.target);
      if(!p)return;
      const [t,b,l,h]=bounds(active.current??{start:p,end:p});
      const cols=columns().slice(l,h+1);
      const lines=[];
      for(let r=t;r<=b;r++){
        const row=api().getDisplayedRowAtIndex(r)?.data;
        if(!row)return;
        lines.push(cols.map(col=>String(row[col.getColId() as keyof T]??'').replace(/[\t\r\n]+/g,' ')).join('\t'));
      }
      e.preventDefault();e.stopPropagation();e.clipboardData.setData('text/plain',lines.join('\n'));
    },
    onPasteCapture(e){
      if(editing(e.target))return;
      const p=point(e.target);if(!p)return;
      e.preventDefault();e.stopPropagation();
      const text=e.clipboardData.getData('text/plain');
      if(!text)return;
      const [top,,left]=bounds(active.current??{start:p,end:p});
      const values=text.replace(/\r\n?/g,'\n').replace(/\n$/,'').split('\n').map(x=>x.split('\t'));
      const cols=columns();
      const patches=new Map<string,Patch>();
      for(const [i,line] of values.entries()){
        const row=api().getDisplayedRowAtIndex(top+i)?.data;
        if(!row||row.isSimulated||line.length!==values[0].length||store.editionMode!=='published'){
          message.warning('公開版の実データ行に収まる長方形を指定してください。変更はありません。');return;
        }
        const patch:Patch={};
        for(const [j,v] of line.entries()){
          const field=writable.find(f=>f===cols[left+j]?.getColId());
          if(!field || (field==='title'&&!v.trim())){
            message.warning('仕様名・対象利用者・操作・応答の列だけに貼り付けできます。仕様名は必須です。');return;
          }
          patch[field]=v;
        }
        patches.set(row.id,patch);
      }
      store.pasteText(patches);
      message.success(patches.size+'行を下書きに反映');
    }
  };
  return {events,label,selected,reset};
}
