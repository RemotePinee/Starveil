/**
 * 支付通道表单的类型与初值。
 *
 * 单独一个文件给 PayPage 与 PayChannelForm 共用：类型放任何一方都会让另一方
 * 反过来 import 页面，形成"页面 ↔ 组件"的循环依赖。
 */
export type Form = {
  id: number;
  code: string;
  name: string;
  /** 渠道图标 URL（图库/外链）；空表示客户端用内置图标。 */
  icon: string;
  driver: string;
  url: string;
  pid: string;
  key: string;
  type: string;
  sort: string;
  status: string;
};

export const EMPTY: Form = {
  id: 0,
  code: '',
  name: '',
  icon: '',
  driver: 'epay',
  url: '',
  pid: '',
  key: '',
  type: 'alipay',
  sort: '10',
  status: 'published',
};
