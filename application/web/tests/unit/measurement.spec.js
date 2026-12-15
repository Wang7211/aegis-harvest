import {describe,it,expect} from 'vitest'
import {temperatureRange,measurementValues} from '@/utils/measurement'
describe('signed temperature summaries',()=>{
 it('counts nonempty rows and preserves negative temperatures',()=>expect(temperatureRange('time,temperature\na,-2.5\n\nb,12.5\n')).toEqual({min:-2.5,max:12.5,count:2}))
 it.each(['time,value\na,4','time,temperature\na,','time,temperature\na,0x20','time,temperature\na,Infinity','time,temperature\na,0.0000001'])('rejects malformed measurement %s',text=>expect(()=>temperatureRange(text)).toThrow())
 it('uses stable decimal strings in the summary commitment',()=>expect(measurementValues({source:'manual-csv',actor:'A',count:2,min:-20,max:12.5,plainHash:'h'})).toEqual(['manual-csv','A','2','-20','12.5','h']))
})
