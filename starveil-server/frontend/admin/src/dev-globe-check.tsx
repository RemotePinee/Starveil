// 临时验证页：只在浏览器里看 GlobeRegions 的点与弧线，验收后删除。
import { createRoot } from 'react-dom/client';
import { GlobeRegions } from '@/components/charts/GlobeRegions';
import '@/styles/global.css';

const items = [
  { region: '广东', count: 4200 },
  { region: '浙江', count: 3100 },
  { region: '江苏', count: 2700 },
  { region: '北京', count: 2100 },
  { region: '上海', count: 1800 },
  { region: '四川', count: 1300 },
  { region: '山东', count: 900 },
  { region: '湖北', count: 600 },
  { region: '福建', count: 420 },
  { region: '河南', count: 300 },
  { region: '新疆', count: 120 },
  { region: '云南', count: 80 },
];

createRoot(document.getElementById('root')!).render(
  <main className="min-h-screen bg-canvas p-8">
    <section className="w-96 rounded-tile border border-line bg-tile p-3">
      <GlobeRegions items={items} total={20000} />
    </section>
  </main>,
);
