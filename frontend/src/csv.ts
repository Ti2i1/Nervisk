// Network device strings may originate from an untrusted syslog or SNMP
// source. Quote fields and neutralize spreadsheet formulas at export time.
export function csvCell(value:unknown){
 if(value==null)return ''
 if(typeof value==='number'||typeof value==='boolean')return String(value)
 const text=String(value).replace(/^[\s\u0000-\u001f\ufeff]*[=+@\-]/,"'$&")
 return '"'+text.replaceAll('"','""')+'"'
}
export function csvRows(header:string,rows:unknown[][]){
 return [header,...rows.map(row=>row.map(csvCell).join(','))].join('\r\n')+'\r\n'
}
