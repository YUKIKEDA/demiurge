import source from '../../Q379-389.md?raw';
import type {DecisionItem} from './types';

// Later decisions have summaries only. Keep the verbatim Q1–378 archive unchanged.
const additions:DecisionItem[]=source.split('\n').filter(line=>line.startsWith('| Q')).map(line=>{
  const [,heading,body]=line.split('|').map(x=>x.trim());
  const [id,...words]=heading.split(' ');
  const num=Number(id.slice(1));
  const title=words.join(' ');
  const clarification=num===385?' 後続訂正：本体を一度押して詳細を開く。山形は展開・収納専用。':'';
  const targetSpecId=num===379?'SP-05a':'SP-05b';
  return {
    id,num,title,topic:title,range:'Q379〜389',roundGroup:'総合マップの操作と可読性（Q379〜389）',
    originKind:'合意要旨',sourceDoc:'Q379-389.md',background:body+clarification,
    directRefs:[],constraintRefs:[],candidateRefs:[targetSpecId],relatedNeeds:['N05'],
    verifyTargetView:'総合マップ',verifyAction:body+clarification,remainingIssue:'仕様との対応候補を確認し、操作結果と利用者成果を別々に評価する',
    promptExcerpt:'原文未収録。合意要旨　'+body,options:[],recommendation:clarification,
    aaDiagram:'',userReplyText:'',rejectedFirstDraft:null,resolutionState:'agreed',userSupplementNote:'',
    subItems:[{id:id+'-1',label:title,targetSpecId,status:'partial',rationale:'対応候補。実装・操作・成果の確認は別途必要'}]
  };
});
export function includeMapAgreements(decisions:DecisionItem[]){
  const ids=new Set(decisions.map(x=>x.id));
  return [...decisions,...additions.filter(x=>!ids.has(x.id))];
}
