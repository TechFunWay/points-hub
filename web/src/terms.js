import { ref } from 'vue';

// 文案语言包：管理端与用户端共用同一套称谓，来源是系统配置里的 terms。
// 页面只读这里的 terms，不在模板里写死「成员 / 部门 / 积分 / 礼品」。
export const DEFAULT_TERMS = {
  member: '成员',
  group: '分组',
  points: '积分',
  reward: '礼品',
  subtitle: '成员积分与礼品兑换',
};

export const TERM_FIELDS = [
  { key: 'member', label: '成员称谓', placeholder: '成员 / 员工 / 会员', example: '成员管理' },
  { key: 'group', label: '分组称谓', placeholder: '分组 / 部门 / 门店', example: '部门分布' },
  { key: 'points', label: '积分称谓', placeholder: '积分 / 质量积分 / 福利积分', example: '积分录入' },
  { key: 'reward', label: '权益称谓', placeholder: '礼品 / 礼品券 / 福利礼品', example: '礼品管理' },
  { key: 'subtitle', label: '用户端副标题', placeholder: '一句话说明这个系统用来做什么', example: '' },
];

export const LANG_PRESETS = [
  { key: 'general', name: '通用', desc: '成员 / 分组 / 积分 / 礼品', terms: { member: '成员', group: '分组', points: '积分', reward: '礼品', subtitle: '成员积分与礼品兑换' } },
  { key: 'factory', name: '工厂', desc: '员工 / 部门 / 质量积分 / 礼品', terms: { member: '员工', group: '部门', points: '质量积分', reward: '礼品', subtitle: '车间质量奖惩与礼品兑换' } },
  { key: 'store', name: '门店', desc: '会员 / 门店 / 积分 / 礼品券', terms: { member: '会员', group: '门店', points: '积分', reward: '礼品券', subtitle: '会员积分与权益兑换' } },
  { key: 'enterprise', name: '企业', desc: '员工 / 部门 / 福利积分 / 福利礼品', terms: { member: '员工', group: '部门', points: '福利积分', reward: '福利礼品', subtitle: '员工激励与福利兑换' } },
];

export const terms = ref({ ...DEFAULT_TERMS });

export function normalizeTerms(t) {
  const src = t || {};
  const out = {};
  Object.keys(DEFAULT_TERMS).forEach((k) => {
    const v = String(src[k] == null ? '' : src[k]).trim();
    out[k] = v || DEFAULT_TERMS[k];
  });
  return out;
}

export function applyTerms(t) {
  terms.value = normalizeTerms(t);
}

// 与预设逐字段比对，全等才算命中预设，否则是自定义。
export function presetOf(t) {
  const n = normalizeTerms(t);
  const hit = LANG_PRESETS.find((p) => Object.keys(DEFAULT_TERMS).every((k) => p.terms[k] === n[k]));
  return hit ? hit.key : 'custom';
}
