<script lang="ts">
  import HelpNote from './HelpNote.svelte';
 import { onMount } from 'svelte';
 import type { Analysis } from '../lib/types';
 import { echarts, palette } from '../lib/charts';
 import { watchSize } from '../lib/chartPerf';
 import { axisLabels, chartRange, chartTime } from '../lib/chartTime';
 import { theme } from '../lib/theme.svelte';
 import { volumeData } from '../lib/volume';
 import { zoomView } from '../lib/zoomView.svelte';
 import { zoomable } from '../lib/chartZoom';
 let { analysis: whole, zone }: { analysis:Analysis; zone:string }=$props();
 // The counts follow the zoom window; at the top that is the whole result.
 const analysis=$derived(zoomView.analysisFor(whole));
 let first=$state(0),last=$state(119),focus=$state(''),search=$state(''),page=$state(0);
 let node=$state<HTMLDivElement>(),chart=$state<ReturnType<typeof echarts.init>>();
 const data=$derived(volumeData(analysis.query,analysis.requestVolume??[],first,last,8,focus));
 const filtered=$derived(data.apis.filter(api=>(api.controller+'.'+api.action).toLowerCase().includes(search.toLowerCase())));
 const currentPage=$derived(Math.min(page,Math.max(0,Math.ceil(filtered.length/10)-1)));
 const stamp=(at:number)=>chartTime(at,zone,{zone:false});
 // Colours are taken from the palette out of order so the first (largest) bars are blue, orange and purple, never the red or green that read as good/bad.
 const barColors=(p:ReturnType<typeof palette>)=>[1,2,3,5,6,7,0,4].map(i=>p.series[i]);
 $effect(()=>{analysis;first=0;last=119;focus='';page=0;search='';});
 onMount(()=>{if(!node)return;chart=echarts.init(node);const stopSize=watchSize(node,()=>chart?.resize());chart.on('click',(event)=>{if(typeof event.dataIndex==='number'){if(first===0&&last>=data.allSlots.length-1&&zoomView.zoomSlot(event.dataIndex))return;const selected=data.first+event.dataIndex;first=selected;last=selected;page=0;}});return()=>{stopSize();chart?.dispose();};});
 $effect(()=>{if(!chart)return;void theme.epoch;const p=palette(),axis={axisLine:{lineStyle:{color:p.axisLine}},axisLabel:{color:p.text2},nameTextStyle:{color:p.text2}};chart.setOption({animation:false,color:[...barColors(p),p.pending],textStyle:{color:p.text2},tooltip:{trigger:'axis',renderMode:'richText',confine:true,formatter:(items:any)=>{const rows=Array.isArray(items)?items:[items];const slot=data.slots[rows[0]?.dataIndex];if(!slot)return '';const listed=rows.filter((row:any)=>Number(row.value)>0).map((row:any)=>row.seriesName+': '+Number(row.value).toLocaleString());return chartRange(slot.start,slot.end,zone)+'\n'+(listed.length?listed.join('\n'):'No requests started');}},legend:{type:'scroll',top:0,textStyle:{fontSize:11,color:p.text2},pageTextStyle:{color:p.text2},formatter:(name:string)=>name.length>42?name.slice(0,39)+'…':name},grid:{left:65,right:20,top:65,bottom:65},xAxis:{type:'category',name:'Request start time ('+zone+')',nameLocation:'middle',nameGap:42,data:axisLabels(data.slots.map(slot=>slot.at),zone),...axis,axisTick:{show:false},axisLabel:{color:p.text2,interval:0,hideOverlap:true,fontSize:11}},yAxis:{type:'value',name:'Requests started',minInterval:1,...axis,splitLine:{lineStyle:{color:p.grid}}},series:data.series.map(series=>({name:series.name,type:'bar',stack:'requests',emphasis:{focus:'series'},data:series.counts}))},true);});
</script>
<section class="data-section request-volume" aria-label="Request counts by API">
 <HelpNote id="request-volume" />
 <div class="section-heading"><div><h3>How many requests happened, and which APIs were they?</h3><p>Each bar is a time slice. Its height is the number of requests that started; its colors identify individual APIs.</p></div></div>
 <div class="volume-controls"><label>Window starts<select aria-label="Request volume window starts" value={data.first} onchange={(event)=>{first=Number(event.currentTarget.value);if(last<first)last=first;page=0;}}>{#each data.allSlots as slot,i}<option value={i}>{stamp(slot.start)}</option>{/each}</select></label><label>Window ends<select aria-label="Request volume window ends" value={data.last} onchange={(event)=>{last=Number(event.currentTarget.value);if(first>last)first=last;page=0;}}>{#each data.allSlots as slot,i}<option value={i}>{stamp(slot.end)}</option>{/each}</select></label><button class="secondary-button" onclick={()=>{first=0;last=119;focus='';page=0;}}>Full investigation window</button>{#if focus}<button class="secondary-button" onclick={()=>{focus='';page=0;}}>Show all APIs</button>{/if}</div>
 <p class="volume-summary"><strong>{data.total.toLocaleString()} requests · {data.apis.length.toLocaleString()} API names</strong>{#if data.slots.length}{' · '+chartRange(data.slots[0].start,data.slots[data.slots.length-1].end,zone)}{/if}</p>
 <p class="activity-explanation">The eight busiest API names are colored separately; Other APIs includes every remaining name. Matching controller/action names are combined across selected sources, request types and outcomes. Counts include missing or unusable response timings and follow this comparison’s filters. This counts requests that started in the window, not ones already running. Click a bar to inspect that time slice, or use the window controls. Slice boundaries follow the comparison’s chart interval; changing them uses the current result.</p>
 {#if analysis.sources.some(source=>!source.ok)}<div class="inline-error" role="status">Some sources failed. These counts cover successful sources only; zero does not establish that no activity occurred in failed sources.</div>{/if}
 {#if analysis.requestVolume==null}<p class="sample-note">Run analysis again to load request counts for this result.</p>{:else if !data.total}<p class="sample-note">No matching request starts in this window. Choose a wider window or clear the selected API.</p>{/if}
 <div class="volume-chart" bind:this={node} use:zoomable={{chart:()=>chart,click:false}} role="img" aria-label={'Stacked request-count histogram: '+data.total+' requests across '+data.apis.length+' API names. Exact counts are listed below.'}></div>
 <div class="volume-table-heading"><h4>Exact counts in this window</h4><label>Find an API<input type="search" aria-label="Find an API in request counts" bind:value={search} oninput={()=>page=0} placeholder="Controller or action" /></label></div>
 <div class="volume-table-wrap"><table class="volume-table"><thead><tr><th scope="col">API name</th><th scope="col">Requests</th><th scope="col">Share</th><th scope="col">Chart</th></tr></thead><tbody>{#each filtered.slice(currentPage*10,currentPage*10+10) as api (api.key)}<tr><th scope="row">{api.controller||'(unnamed controller)'}.{api.action||'(unnamed action)'}</th><td>{api.total.toLocaleString()}</td><td>{data.total?(api.total/data.total*100).toFixed(1):'0'}%</td><td><button type="button" class="quiet-button row-action" aria-label={'Show only '+(api.controller||'(unnamed controller)')+'.'+(api.action||'(unnamed action)')+' in histogram'} onclick={()=>{focus=api.key;search='';page=0;}}>Show only</button></td></tr>{/each}</tbody></table></div>
 <div class="pagination-row"><span>{filtered.length.toLocaleString()} matching API names · page {currentPage+1} of {Math.max(1,Math.ceil(filtered.length/10))}</span><div><button class="secondary-button" disabled={currentPage===0} onclick={()=>page=currentPage-1}>Previous APIs</button><button class="secondary-button" disabled={(currentPage+1)*10>=filtered.length} onclick={()=>page=currentPage+1}>Next APIs</button></div></div>
</section>
