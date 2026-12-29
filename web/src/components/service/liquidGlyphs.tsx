import { useId } from 'react';
import type { GlassTone } from '../../lib/icons';

export interface LiquidToneOptics {
  /** Chinese display name */
  label: string;
  /** 3-stop luminous translucent Apple Liquid Glass tile base */
  top: string;
  mid: string;
  bottom: string;
  /** Luminous bottom internal refraction caustic RGB */
  causticRGB: string;
  /** Soft colored ambient cast shadow RGB */
  shadowRGB: string;
  /** Thick pearlescent milky-glass foreground gradient stops */
  pearlMid: string;
  pearlEnd: string;
  /** Subtle extruded thickness rim color beneath thick milky glass */
  bevelBottom: string;
  /** Translucent tinted secondary glass layer stops */
  glassTop: string;
  glassBottom: string;
  /** Tinted internal detail / non-stark-white accent stroke or fill */
  detailFill: string;
  detailDeep: string;
  /** Colored refractive drop shadow behind thick milky emblem */
  glyphShadow: string;
  /** Secondary light frosted tile styling (MeView / Logs / KPI badges) */
  frostedRGB: string;
  frostedText: string;
  frostedTintEnd: string;
}

/**
 * 10-Tone Apple Liquid Glass (iOS 26 / macOS Tahoe 液态玻璃) Optical Material System.
 * Airy, luminous, translucent mineral crystal — lighter and watery-clear with crisp edge lensing,
 * zero heavy charcoal darkness and zero harsh neon candy.
 */
export const LIQUID_TONE_OPTICS: Record<GlassTone, LiquidToneOptics> = {
  // 烟银冷蓝（透亮冷钛银蓝玻璃）
  obsidian: {
    label: '烟银冷蓝',
    top: '#8A9EB9',
    mid: '#687C99',
    bottom: '#4E6280',
    causticRGB: '198,224,255',
    shadowRGB: '58,78,108',
    pearlMid: '#F5F9FF',
    pearlEnd: '#DCE8FA',
    bevelBottom: '#BDD4F2',
    glassTop: '#D4E6FC',
    glassBottom: '#9CBCE4',
    detailFill: '#A8CAF5',
    detailDeep: '#354969',
    glyphShadow: '#2A3B56',
    frostedRGB: '74,94,124',
    frostedText: '#334663',
    frostedTintEnd: '#EFF4FA'
  },
  // 晴空琉璃（澄澈天青琉璃蓝玻璃）
  sapphire: {
    label: '晴空琉璃',
    top: '#82B9F7',
    mid: '#5B98E5',
    bottom: '#417AC9',
    causticRGB: '186,232,255',
    shadowRGB: '46,104,186',
    pearlMid: '#F5FAFF',
    pearlEnd: '#DCEFFF',
    bevelBottom: '#B2DAFF',
    glassTop: '#CEE9FF',
    glassBottom: '#8EC7FA',
    detailFill: '#9ED6FF',
    detailDeep: '#285CA6',
    glyphShadow: '#204E91',
    frostedRGB: '62,118,196',
    frostedText: '#255294',
    frostedTintEnd: '#EDF5FE'
  },
  // 冰川雾蓝（轻盈冷雾冰晶玻璃）
  steel: {
    label: '冰川雾蓝',
    top: '#9ABBE0',
    mid: '#7498C2',
    bottom: '#567CA6',
    causticRGB: '214,240,255',
    shadowRGB: '68,106,148',
    pearlMid: '#F7FBFF',
    pearlEnd: '#E0F0FD',
    bevelBottom: '#BDDCF7',
    glassTop: '#D9EEFE',
    glassBottom: '#A0C8EB',
    detailFill: '#B2DAF8',
    detailDeep: '#3A5D85',
    glyphShadow: '#2F4F73',
    frostedRGB: '84,120,162',
    frostedText: '#335378',
    frostedTintEnd: '#EFF6FC'
  },
  // 暮岚鸢尾（柔雾紫蓝鸢尾玻璃）
  indigo: {
    label: '暮岚鸢尾',
    top: '#9BA8EE',
    mid: '#7483D6',
    bottom: '#5867BC',
    causticRGB: '210,220,255',
    shadowRGB: '74,88,168',
    pearlMid: '#F7F8FF',
    pearlEnd: '#E3E7FF',
    bevelBottom: '#C2CBFC',
    glassTop: '#D9E0FF',
    glassBottom: '#A6B5F5',
    detailFill: '#B8C4FA',
    detailDeep: '#3B4896',
    glyphShadow: '#303C82',
    frostedRGB: '86,100,182',
    frostedText: '#3A468F',
    frostedTintEnd: '#F0F2FD'
  },
  // 烟紫水晶（低饱和薰衣草烟紫晶石）
  violet: {
    label: '烟紫水晶',
    top: '#B8A2EC',
    mid: '#927AD4',
    bottom: '#755CBA',
    causticRGB: '234,216,255',
    shadowRGB: '104,80,170',
    pearlMid: '#FAF8FF',
    pearlEnd: '#EEE4FF',
    bevelBottom: '#D6C0FA',
    glassTop: '#E8D8FF',
    glassBottom: '#C0A4F4',
    detailFill: '#D2BAFA',
    detailDeep: '#543C99',
    glyphShadow: '#463085',
    frostedRGB: '112,88,182',
    frostedText: '#513C8E',
    frostedTintEnd: '#F4F0FD'
  },
  // 青玉海雾（通透海玻璃翡翠青玉）
  emerald: {
    label: '青玉海雾',
    top: '#74CEB2',
    mid: '#4EAC8F',
    bottom: '#358E73',
    causticRGB: '186,252,230',
    shadowRGB: '38,126,98',
    pearlMid: '#F5FEF9',
    pearlEnd: '#DCF7ED',
    bevelBottom: '#B0EBD6',
    glassTop: '#C8F7E6',
    glassBottom: '#84DCBF',
    detailFill: '#9FEDD3',
    detailDeep: '#1D6B53',
    glyphShadow: '#165A45',
    frostedRGB: '50,138,110',
    frostedText: '#226953',
    frostedTintEnd: '#EDF9F5'
  },
  // 峡湾海青（澄净海蓝碧波玻璃）
  teal: {
    label: '峡湾海青',
    top: '#74C7DA',
    mid: '#4EA2B8',
    bottom: '#36859C',
    causticRGB: '188,246,255',
    shadowRGB: '40,118,140',
    pearlMid: '#F4FDFF',
    pearlEnd: '#DAF5FC',
    bevelBottom: '#AEE6F5',
    glassTop: '#C5F2FC',
    glassBottom: '#82D3E6',
    detailFill: '#9EE6F5',
    detailDeep: '#1E6378',
    glyphShadow: '#185466',
    frostedRGB: '52,130,154',
    frostedText: '#225E72',
    frostedTintEnd: '#EDF8FB'
  },
  // 蔷薇粉晶（通透玫瑰石英粉晶）
  rose: {
    label: '蔷薇粉晶',
    top: '#E69FB6',
    mid: '#C97994',
    bottom: '#AC5E7A',
    causticRGB: '255,216,230',
    shadowRGB: '150,74,102',
    pearlMid: '#FFF8FA',
    pearlEnd: '#FDE3EC',
    bevelBottom: '#F5BFD2',
    glassTop: '#FFDCE8',
    glassBottom: '#EAA8BF',
    detailFill: '#F9C0D4',
    detailDeep: '#7D3A52',
    glyphShadow: '#6B2E44',
    frostedRGB: '164,88,114',
    frostedText: '#7D3B52',
    frostedTintEnd: '#FCF2F5'
  },
  // 琥珀香槟（暖阳香槟蜜糖玻璃）
  amber: {
    label: '琥珀香槟',
    top: '#EBBE7E',
    mid: '#D19B56',
    bottom: '#B47E3C',
    causticRGB: '255,236,188',
    shadowRGB: '154,104,46',
    pearlMid: '#FFFBF5',
    pearlEnd: '#FDEED6',
    bevelBottom: '#F5D2A0',
    glassTop: '#FFEBC8',
    glassBottom: '#EBC286',
    detailFill: '#FCD8A2',
    detailDeep: '#805320',
    glyphShadow: '#6C4418',
    frostedRGB: '168,116,56',
    frostedText: '#7A5020',
    frostedTintEnd: '#FCF6EE'
  },
  // 钛银云雾（阳极磨砂钛银透明玻璃）
  slate: {
    label: '钛银云雾',
    top: '#ABB8CA',
    mid: '#8594A8',
    bottom: '#67778E',
    causticRGB: '232,240,252',
    shadowRGB: '84,100,122',
    pearlMid: '#F9FBFE',
    pearlEnd: '#E5EDF7',
    bevelBottom: '#C8D6E8',
    glassTop: '#DFE8F4',
    glassBottom: '#B2C2D4',
    detailFill: '#C7D6E8',
    detailDeep: '#46556B',
    glyphShadow: '#384659',
    frostedRGB: '100,116,138',
    frostedText: '#3E4E63',
    frostedTintEnd: '#F2F5F9'
  }
};

interface GlyphContext {
  body: string;
  glass: string;
  accent: string;
  bevel: string;
  sh: string;
  rim: string;
  detail: string;
  deep: string;
  opt: LiquidToneOptics;
}

/**
 * 48 Hand-Crafted Apple Liquid Glass Multi-Layer Sculpted SVG Emblems (viewBox 0 0 36 36).
 * Every icon composes 3 physical optical layers:
 *   1. Translucent color-tinted back glass sheet / secondary mount (soft tinted crystal, NOT stark white)
 *   2. Thick sculpted pearlescent milky-white foreground body with directional beveled glass edge & colored refractive shadow
 *   3. Unique per-icon harmonic glass accent / non-white internal detail
 */
function renderGlyphLayers(key: string, ctx: GlyphContext) {
  const { body, glass, accent, bevel, sh, rim, detail, deep } = ctx;

  switch (key) {
    // ── AI & Agents (8) ────────────────────────────────────────────────────────
    case 'ai':
      return (
        <>
          <circle cx="16.4" cy="18.2" r="10.4" fill={glass} opacity="0.52" stroke={rim} strokeWidth="0.7" />
          <path
            d="M15.8 6.6 C16.8 13.1 18.8 15.1 25.3 16 C18.8 16.9 16.8 18.9 15.8 25.4 C14.8 18.9 12.8 16.9 6.3 16 C12.8 15.1 14.8 13.1 15.8 6.6 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            filter={sh}
          />
          {/* Harmonic glacier-cyan & soft lavender secondary sparkles */}
          <path
            d="M26.4 8 C26.8 10.6 27.6 11.4 30.2 11.8 C27.6 12.2 26.8 13 26.4 15.6 C26 13 25.2 12.2 22.6 11.8 C25.2 11.4 26 10.6 26.4 8 Z"
            fill="#C7E8FF"
            fillOpacity="0.92"
            stroke={rim}
            strokeWidth="0.55"
          />
          <circle cx="24.6" cy="25.2" r="2.4" fill={accent} fillOpacity="0.88" stroke={rim} strokeWidth="0.6" />
        </>
      );

    case 'bot':
      return (
        <>
          <rect x="16.7" y="6.6" width="2.6" height="5.2" rx="1.3" fill={glass} />
          <circle cx="18" cy="6.6" r="2.3" fill="#BBE9FF" stroke={rim} strokeWidth="0.6" />
          <rect x="5" y="16.2" width="4" height="6.4" rx="2" fill={glass} stroke={rim} strokeWidth="0.6" />
          <rect x="27" y="16.2" width="4" height="6.4" rx="2" fill={glass} stroke={rim} strokeWidth="0.6" />
          <rect x="7.8" y="11" width="20.4" height="17.2" rx="6" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          {/* Tinted translucent optical visor (non-white) */}
          <rect x="10.8" y="15" width="14.4" height="7.6" rx="3.8" fill={deep} fillOpacity="0.56" stroke={rim} strokeWidth="0.55" />
          <circle cx="14.8" cy="18.8" r="1.95" fill="#BCEEFF" />
          <circle cx="21.2" cy="18.8" r="1.95" fill="#BCEEFF" />
          <rect x="15.2" y="24.5" width="5.6" height="1.8" rx="0.9" fill={deep} fillOpacity="0.34" />
        </>
      );

    case 'brain':
      return (
        <>
          <path
            d="M18.6 8.6 C22.8 8.2 26.2 10.6 26.4 14 C28.6 15.2 29.2 18.6 27.4 20.9 C27.8 24.4 24.8 27.6 20.6 27.4 C19.5 27.4 18.6 26.7 18.6 25.5 Z"
            fill={glass}
            stroke={rim}
            strokeWidth="0.75"
          />
          <path
            d="M17.4 8.6 C13.2 8.2 9.8 10.6 9.6 14 C7.4 15.2 6.8 18.6 8.6 20.9 C8.2 24.4 11.2 27.6 15.4 27.4 C16.5 27.4 17.4 26.7 17.4 25.5 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            filter={sh}
          />
          <path d="M20.6 13.8 H23.6 M20.6 18.5 H24.6 M20.6 23 H23.2" stroke={detail} strokeWidth="1.75" strokeLinecap="round" opacity="0.95" />
          <circle cx="24.2" cy="13.8" r="1.6" fill="#D8F3FF" />
          <circle cx="25.4" cy="18.5" r="1.6" fill="#D8F3FF" />
          <circle cx="23.8" cy="23" r="1.6" fill="#D8F3FF" />
          <path d="M12.2 15.2 C13.8 15.2 14.5 16.4 14.5 17.8 C14.5 19.6 13.3 20.8 12.2 21.4" stroke={deep} strokeOpacity="0.34" strokeWidth="1.75" strokeLinecap="round" fill="none" />
        </>
      );

    case 'workflow':
      return (
        <>
          <path
            d="M15 12.2 H18.5 C20.4 12.2 20.8 13.4 20.8 15.2 V20.8 C20.8 22.6 21.8 23.6 23.6 23.6 H24.4"
            stroke={detail}
            strokeWidth="3"
            strokeLinecap="round"
            fill="none"
            opacity="0.92"
          />
          <path d="M11.6 15.8 V21.2 C11.6 22.6 12.6 23.6 14 23.6 H16.4" stroke={glass} strokeWidth="2.5" strokeLinecap="round" fill="none" />
          <rect x="21.4" y="8" width="7.4" height="7.4" rx="2.6" fill={glass} stroke={rim} strokeWidth="0.7" />
          <rect x="7.2" y="8.2" width="8.6" height="8.6" rx="3" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <rect x="19.6" y="19.2" width="9.2" height="9.2" rx="3.2" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <circle cx="24.2" cy="23.8" r="2.15" fill={deep} fillOpacity="0.44" />
          <circle cx="11.5" cy="12.5" r="1.85" fill={deep} fillOpacity="0.34" />
        </>
      );

    case 'jupyter':
      return (
        <>
          <g fill={glass} opacity="0.92">
            <rect x="12.1" y="5.5" width="2.6" height="4.5" rx="1.3" />
            <rect x="16.7" y="5.5" width="2.6" height="4.5" rx="1.3" />
            <rect x="21.3" y="5.5" width="2.6" height="4.5" rx="1.3" />
            <rect x="12.1" y="26" width="2.6" height="4.5" rx="1.3" />
            <rect x="16.7" y="26" width="2.6" height="4.5" rx="1.3" />
            <rect x="21.3" y="26" width="2.6" height="4.5" rx="1.3" />
            <rect x="5.5" y="12.1" width="4.5" height="2.6" rx="1.3" />
            <rect x="5.5" y="16.7" width="4.5" height="2.6" rx="1.3" />
            <rect x="5.5" y="21.3" width="4.5" height="2.6" rx="1.3" />
            <rect x="26" y="12.1" width="4.5" height="2.6" rx="1.3" />
            <rect x="26" y="16.7" width="4.5" height="2.6" rx="1.3" />
            <rect x="26" y="21.3" width="4.5" height="2.6" rx="1.3" />
          </g>
          <rect x="9.2" y="9.2" width="17.6" height="17.6" rx="4.4" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <rect x="13.2" y="13.2" width="9.6" height="9.6" rx="2.6" fill="#F6C87E" fillOpacity="0.72" stroke={deep} strokeOpacity="0.24" strokeWidth="0.7" />
          <rect x="15.8" y="15.8" width="4.4" height="4.4" rx="1.3" fill={deep} fillOpacity="0.40" />
        </>
      );

    case 'webhook':
      return (
        <>
          <path d="M18 11.4 L11.4 23.4 M18 11.4 L24.6 23.4 M11.4 23.4 H24.6" stroke={detail} strokeWidth="3.1" strokeLinecap="round" opacity="0.82" />
          <circle cx="11.2" cy="23.8" r="4.6" fill={glass} stroke={rim} strokeWidth="0.75" />
          <circle cx="24.8" cy="23.8" r="4.6" fill={glass} stroke={rim} strokeWidth="0.75" />
          <circle cx="11.2" cy="23.8" r="1.9" fill={deep} fillOpacity="0.42" />
          <circle cx="24.8" cy="23.8" r="1.9" fill={deep} fillOpacity="0.42" />
          <circle cx="18" cy="11.4" r="5.3" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <circle cx="18" cy="11.4" r="2.1" fill={deep} fillOpacity="0.38" />
        </>
      );

    case 'search':
      return (
        <>
          <path d="M22.2 22.2 L28.4 28.4" stroke={detail} strokeWidth="5.0" strokeLinecap="round" />
          <path d="M22.6 22.6 L28.0 28.0" stroke={body} strokeWidth="3.5" strokeLinecap="round" filter={sh} />
          <circle cx="16.2" cy="16.2" r="8.2" fill="#C9E6FC" fillOpacity="0.48" />
          <circle cx="16.2" cy="16.2" r="8.4" fill="none" stroke={body} strokeWidth="3.8" filter={sh} />
          <path d="M12.3 13.1 A 5.2 5.2 0 0 1 17.6 11.0" stroke="#FFFFFF" strokeOpacity="0.88" strokeWidth="1.75" strokeLinecap="round" fill="none" />
        </>
      );

    case 'mic':
      return (
        <>
          <path d="M10.2 17.2 A 7.8 7.8 0 0 0 25.8 17.2" fill="none" stroke={detail} strokeWidth="3.1" strokeLinecap="round" opacity="0.94" />
          <path d="M18 25 V29.2" stroke={detail} strokeWidth="3.1" strokeLinecap="round" opacity="0.92" />
          <rect x="12.8" y="28.1" width="10.4" height="2.8" rx="1.4" fill={glass} stroke={rim} strokeWidth="0.65" />
          <rect x="12.8" y="6.6" width="10.4" height="15.4" rx="5.2" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <rect x="15.2" y="10.6" width="5.6" height="1.6" rx="0.8" fill={deep} fillOpacity="0.36" />
          <rect x="15.2" y="13.8" width="5.6" height="1.6" rx="0.8" fill={deep} fillOpacity="0.36" />
          <rect x="15.2" y="17" width="5.6" height="1.6" rx="0.8" fill={deep} fillOpacity="0.36" />
        </>
      );

    // ── Dev & Delivery (10) ────────────────────────────────────────────────────
    case 'code':
      return (
        <>
          <rect x="6" y="8" width="24" height="20" rx="5.6" fill={glass} opacity="0.66" stroke={rim} strokeWidth="0.8" />
          {/* Soft pale-cyan center slash */}
          <path d="M19.8 12 L16.2 24" stroke="#BFEAFF" strokeWidth="3.1" strokeLinecap="round" />
          {/* Thick sculpted milky-white angle brackets */}
          <path
            d="M13.5 13 L8.6 18 L13.5 23"
            fill="none"
            stroke={body}
            strokeWidth="3.7"
            strokeLinecap="round"
            strokeLinejoin="round"
            filter={sh}
          />
          <path
            d="M22.5 13 L27.4 18 L22.5 23"
            fill="none"
            stroke={body}
            strokeWidth="3.7"
            strokeLinecap="round"
            strokeLinejoin="round"
            filter={sh}
          />
        </>
      );

    case 'terminal':
      return (
        <>
          <rect x="6" y="7.8" width="24" height="20.4" rx="5.6" fill={glass} opacity="0.68" stroke={rim} strokeWidth="0.8" />
          {/* Subtle traffic-light glass dots */}
          <circle cx="10.4" cy="11.3" r="1.2" fill="#FBB7C7" fillOpacity="0.95" />
          <circle cx="14" cy="11.3" r="1.2" fill="#FCE2A8" fillOpacity="0.95" />
          <circle cx="17.6" cy="11.3" r="1.2" fill="#AEF1D8" fillOpacity="0.95" />
          {/* Thick sculpted milky-white > chevron */}
          <path
            d="M10.2 16 L15.4 20.1 L10.2 24.2"
            fill="none"
            stroke={body}
            strokeWidth="3.6"
            strokeLinecap="round"
            strokeLinejoin="round"
            filter={sh}
          />
          {/* Tinted glacier-blue cursor bar */}
          <rect x="18" y="21.9" width="7.8" height="3" rx="1.5" fill="#B8DFFF" stroke={rim} strokeWidth="0.5" />
        </>
      );

    case 'git':
      return (
        <>
          <path d="M12.2 11.4 V24.6" stroke={body} strokeWidth="3.6" strokeLinecap="round" filter={sh} />
          <path d="M23.8 14.4 C23.8 19.6 19.8 21.8 12.8 23.2" fill="none" stroke={detail} strokeWidth="3.2" strokeLinecap="round" opacity="0.94" />
          <circle cx="23.8" cy="12.6" r="4.1" fill={glass} stroke={rim} strokeWidth="0.75" />
          <circle cx="23.8" cy="12.6" r="1.65" fill={deep} fillOpacity="0.42" />
          <circle cx="12.2" cy="10.6" r="4.2" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <circle cx="12.2" cy="25.2" r="4.2" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <circle cx="12.2" cy="10.6" r="1.65" fill={deep} fillOpacity="0.34" />
          <circle cx="12.2" cy="25.2" r="1.65" fill={deep} fillOpacity="0.34" />
        </>
      );

    case 'docker':
      return (
        <>
          <path d="M18 18.2 L28.4 12.6 V23.4 L18 29.2 Z" fill={detail} fillOpacity="0.58" stroke={rim} strokeWidth="0.7" strokeLinejoin="round" />
          <path d="M18 18.2 L7.6 12.6 V23.4 L18 29.2 Z" fill={glass} fillOpacity="0.9" stroke={rim} strokeWidth="0.7" strokeLinejoin="round" />
          <path d="M18 6.8 L28.4 12.6 L18 18.4 L7.6 12.6 Z" fill={body} stroke={bevel} strokeWidth="0.95" strokeLinejoin="round" filter={sh} />
          <path d="M18 18.4 V28.8" stroke="#FFFFFF" strokeOpacity="0.62" strokeWidth="1.1" strokeLinecap="round" />
        </>
      );

    case 'deploy':
      return (
        <>
          <path d="M12.5 18.8 L7.4 20.6 L11.2 24.4 Z" fill={glass} stroke={rim} strokeWidth="0.65" strokeLinejoin="round" />
          <path d="M17.2 23.5 L15.4 28.6 L11.6 24.8 Z" fill={glass} stroke={rim} strokeWidth="0.65" strokeLinejoin="round" />
          <path d="M9.6 23.2 C7.2 24.4 6.6 26.8 6.6 29.4 C9.2 29.4 11.6 28.8 12.8 26.4 Z" fill="#FFDCAA" fillOpacity="0.92" />
          <path
            d="M27.8 8.2 C22.4 8.2 17.8 10.6 14.4 14.2 L11.6 20.6 L15.4 24.4 L21.8 21.6 C25.4 18.2 27.8 13.6 27.8 8.2 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            strokeLinejoin="round"
            filter={sh}
          />
          <circle cx="20.4" cy="15.6" r="2.75" fill={deep} fillOpacity="0.48" stroke={rim} strokeWidth="0.65" />
          <circle cx="19.6" cy="14.8" r="0.95" fill="#FFFFFF" fillOpacity="0.9" />
        </>
      );

    case 'database':
      return (
        <>
          <path d="M8.6 21.2 V25.2 C8.6 27.7 12.8 29.6 18 29.6 C23.2 29.6 27.4 27.7 27.4 25.2 V21.2 C27.4 23.7 23.2 25.6 18 25.6 C12.8 25.6 8.6 23.7 8.6 21.2 Z" fill={detail} fillOpacity="0.64" stroke={rim} strokeWidth="0.7" />
          <path d="M8.6 15.2 V19.6 C8.6 22.1 12.8 24 18 24 C23.2 24 27.4 22.1 27.4 19.6 V15.2 C27.4 17.7 23.2 19.6 18 19.6 C12.8 19.6 8.6 17.7 8.6 15.2 Z" fill={glass} fillOpacity="0.9" stroke={rim} strokeWidth="0.7" />
          <path d="M8.6 11 V13.8 C8.6 16.3 12.8 18.2 18 18.2 C23.2 18.2 27.4 16.3 27.4 13.8 V11 Z" fill={body} filter={sh} />
          <ellipse cx="18" cy="11" rx="9.4" ry="4.2" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
        </>
      );

    case 'api':
      return (
        <g transform="rotate(-40 18 18)">
          {/* Back-right translucent aqua-glass link */}
          <rect x="16.2" y="13" width="13.8" height="10" rx="5" fill={glass} fillOpacity="0.34" stroke={detail} strokeWidth="3.9" />
          {/* Front-left thick sculpted milky-pearl link */}
          <rect x="6" y="13" width="13.8" height="10" rx="5" fill="none" stroke={body} strokeWidth="4.1" filter={sh} />
          <rect x="6" y="13" width="13.8" height="10" rx="5" fill="none" stroke={rim} strokeWidth="0.65" />
        </g>
      );

    case 'bug':
      return (
        <>
          {/* Stubby rounded blush-rose antennae & legs */}
          <g stroke={detail} strokeWidth="2.6" strokeLinecap="round" opacity="0.94">
            <path d="M14.4 10.6 L12 8.2 M21.6 10.6 L24 8.2" />
            <path d="M10.4 16.6 L7.6 15.8 M25.6 16.6 L28.4 15.8" />
            <path d="M10.2 20.8 L7.4 21.4 M25.8 20.8 L28.6 21.4" />
            <path d="M11.6 24.8 L9.2 26.8 M24.4 24.8 L26.8 26.8" />
          </g>
          {/* Right wing translucent rose-quartz */}
          <path d="M18.6 14 C22.8 14.2 25.4 17 25.4 21 C25.4 24.9 22.8 27.8 18.6 28 Z" fill={glass} stroke={rim} strokeWidth="0.7" />
          {/* Left wing thick sculpted milky-pearl */}
          <path d="M17.4 14 C13.2 14.2 10.6 17 10.6 21 C10.6 24.9 13.2 27.8 17.4 28 Z" fill={body} stroke={bevel} strokeWidth="0.9" filter={sh} />
          {/* Sculpted milky head dome */}
          <path d="M13 13.6 C13 10.4 15.2 8.8 18 8.8 C20.8 8.8 23 10.4 23 13.6 Z" fill={body} stroke={bevel} strokeWidth="0.9" filter={sh} />
        </>
      );

    case 'package':
      return (
        <>
          <path d="M18 18.2 L28.4 12.6 V23.4 L18 29.2 Z" fill={detail} fillOpacity="0.58" stroke={rim} strokeWidth="0.7" strokeLinejoin="round" />
          <path d="M18 18.2 L7.6 12.6 V23.4 L18 29.2 Z" fill={glass} fillOpacity="0.9" stroke={rim} strokeWidth="0.7" strokeLinejoin="round" />
          <path d="M18 6.8 L28.4 12.6 L18 18.4 L7.6 12.6 Z" fill={body} stroke={bevel} strokeWidth="0.95" strokeLinejoin="round" filter={sh} />
          <path d="M12.2 10 L22.6 15.8 L25.4 14.2 L15 8.4 Z" fill="#F8C676" fillOpacity="0.82" />
          <path d="M22.6 15.8 L25.4 14.2 V20 L22.6 21.6 Z" fill="#E3A44E" fillOpacity="0.78" />
        </>
      );

    case 'layers':
      return (
        <>
          <path d="M18 19.6 L28.6 24.2 L18 29.2 L7.4 24.2 Z" fill={detail} fillOpacity="0.58" stroke={rim} strokeWidth="0.7" strokeLinejoin="round" />
          <path d="M18 13.6 L28.6 18.2 L18 23.2 L7.4 18.2 Z" fill={glass} fillOpacity="0.88" stroke={rim} strokeWidth="0.75" strokeLinejoin="round" />
          <path d="M18 7.4 L28.6 12.2 L18 17.2 L7.4 12.2 Z" fill={body} stroke={bevel} strokeWidth="0.95" strokeLinejoin="round" filter={sh} />
        </>
      );

    // ── Ops & Monitoring (8) ───────────────────────────────────────────────────
    case 'server':
      return (
        <>
          <rect x="7" y="19.6" width="22" height="8.6" rx="3.4" fill={glass} stroke={rim} strokeWidth="0.75" />
          <circle cx="11.4" cy="23.9" r="1.6" fill="#B2FCDC" />
          <rect x="19.4" y="22.8" width="6.2" height="2.2" rx="1.1" fill={deep} fillOpacity="0.34" />
          <rect x="7" y="8" width="22" height="8.8" rx="3.4" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <circle cx="11.4" cy="12.4" r="1.7" fill="#3EC296" />
          <rect x="19.4" y="11.3" width="6.2" height="2.2" rx="1.1" fill={deep} fillOpacity="0.3" />
        </>
      );

    case 'pulse':
      return (
        <>
          <rect x="6" y="8" width="24" height="20" rx="6" fill={glass} opacity="0.64" stroke={rim} strokeWidth="0.8" />
          <path d="M8.5 18.4 H27.5" stroke={detail} strokeWidth="1.35" strokeDasharray="2 2.4" opacity="0.65" />
          <path
            d="M8.2 18.4 H12.2 L15.2 11.4 L19.4 24.6 L22.6 16.4 L25 18.4 H27.2"
            fill="none"
            stroke={body}
            strokeWidth="3.5"
            strokeLinecap="round"
            strokeLinejoin="round"
            filter={sh}
          />
          <circle cx="27" cy="18.4" r="2.15" fill="#B0FCE0" stroke={rim} strokeWidth="0.6" />
        </>
      );

    case 'chart':
      return (
        <>
          <rect x="7" y="26.2" width="22" height="2.4" rx="1.2" fill={detail} fillOpacity="0.78" />
          <rect x="8.2" y="17.8" width="5.2" height="7.6" rx="2.2" fill={detail} fillOpacity="0.72" stroke={rim} strokeWidth="0.65" />
          <rect x="15.4" y="13.2" width="5.2" height="12.2" rx="2.2" fill={glass} fillOpacity="0.94" stroke={rim} strokeWidth="0.7" />
          <rect x="22.6" y="8" width="5.2" height="17.4" rx="2.2" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
        </>
      );

    case 'logs':
      return (
        <>
          <rect x="9.6" y="7.6" width="19" height="19.4" rx="4.2" fill={glass} opacity="0.78" stroke={rim} strokeWidth="0.7" />
          <rect x="7.4" y="9.2" width="19" height="19.4" rx="4.2" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <rect x="11" y="13.4" width="11.2" height="2.3" rx="1.15" fill={deep} fillOpacity="0.46" />
          <rect x="11" y="17.8" width="9.2" height="2.3" rx="1.15" fill={deep} fillOpacity="0.32" />
          <rect x="11" y="22.2" width="6.8" height="2.3" rx="1.15" fill="#709ED0" fillOpacity="0.70" />
        </>
      );

    case 'network':
      return (
        <>
          <path d="M18 15 V19.6 M10.6 22.8 V19.6 H25.4 V22.8 M18 19.6 V22.8" fill="none" stroke={detail} strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" opacity="0.94" />
          <rect x="7.6" y="22.4" width="6" height="6" rx="2.2" fill={glass} stroke={rim} strokeWidth="0.7" />
          <rect x="15" y="22.4" width="6" height="6" rx="2.2" fill={glass} stroke={rim} strokeWidth="0.7" />
          <rect x="22.4" y="22.4" width="6" height="6" rx="2.2" fill={glass} stroke={rim} strokeWidth="0.7" />
          <rect x="13.4" y="7.4" width="9.2" height="8.2" rx="3" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <circle cx="18" cy="11.5" r="1.75" fill={deep} fillOpacity="0.36" />
        </>
      );

    case 'shield':
      return (
        <>
          <path
            d="M18 6.8 L27.6 10.6 V17.4 C27.6 23.2 23.4 27.4 18 29.4 C12.6 27.4 8.4 23.2 8.4 17.4 V10.6 Z"
            fill={glass}
            stroke={rim}
            strokeWidth="0.75"
            strokeLinejoin="round"
          />
          <path
            d="M18 6.8 L8.4 10.6 V17.4 C8.4 23.2 12.6 27.4 18 29.4 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            strokeLinejoin="round"
            filter={sh}
          />
          <path
            d="M14.2 18.2 L16.9 20.9 L22.4 15.2"
            fill="none"
            stroke={deep}
            strokeOpacity="0.58"
            strokeWidth="2.8"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </>
      );

    case 'key':
      return (
        <>
          <circle cx="13.8" cy="14.2" r="7.5" fill={glass} opacity="0.58" />
          <path
            d="M19 16.8 L27.4 25.2 C28.2 26 28.2 27.2 27.4 28 C26.6 28.8 25.4 28.8 24.6 28 L23 26.4 L21.4 28 L19.2 25.8 L20.8 24.2 L16.6 20 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.8"
            strokeLinejoin="round"
            filter={sh}
          />
          <circle cx="13.8" cy="14.2" r="6.3" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <circle cx="13.2" cy="13.6" r="2.55" fill={deep} fillOpacity="0.46" />
        </>
      );

    case 'wrench':
      return (
        <>
          {/* Translucent frosted silver-blue hexagonal bolt behind */}
          <path
            d="M23.2 8.6 L28.2 11.5 V17.3 L23.2 20.2 L18.2 17.3 V11.5 Z"
            fill={glass}
            opacity="0.72"
            stroke={rim}
            strokeWidth="0.75"
            strokeLinejoin="round"
          />
          <circle cx="23.2" cy="14.4" r="2.2" fill={deep} fillOpacity="0.36" />
          {/* Clean precision sculpted milky-pearl C-jaw wrench */}
          <path
            d="M20.6 9.8 C18.2 9.2 15.6 10.2 14.3 12.3 C13.2 14.1 13.4 16.4 14.6 18 L8.5 24.1 C7.4 25.2 7.4 27 8.5 28.1 C9.6 29.2 11.4 29.2 12.5 28.1 L18.6 22 C20.2 23.2 22.5 23.4 24.3 22.3 C26.4 21 27.4 18.4 26.8 16 L23.6 19.2 C22.9 19.9 21.8 19.9 21.1 19.2 L17.4 15.5 C16.7 14.8 16.7 13.7 17.4 13 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.9"
            strokeLinejoin="round"
            filter={sh}
          />
          <circle cx="10.5" cy="26.1" r="1.25" fill={deep} fillOpacity="0.34" />
        </>
      );

    // ── Docs, Design & Collab (8) ──────────────────────────────────────────────
    case 'reports':
      return (
        <>
          <path d="M10 7.2 H21 L27 13.2 V26.8 C27 28 26 29 24.8 29 H11.2 C10 29 9 28 9 26.8 V8.2 C9 7.6 9.4 7.2 10 7.2 Z" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <path d="M21 7.2 V11.6 C21 12.5 21.7 13.2 22.6 13.2 H27 Z" fill={glass} stroke={rim} strokeWidth="0.6" />
          <rect x="12.4" y="20.6" width="2.8" height="4.8" rx="1.2" fill={deep} fillOpacity="0.36" />
          <rect x="16.6" y="17.4" width="2.8" height="8" rx="1.2" fill={deep} fillOpacity="0.52" />
          <rect x="20.8" y="14.6" width="2.8" height="10.8" rx="1.2" fill="#6F82DE" fillOpacity="0.82" />
        </>
      );

    case 'doc':
      return (
        <>
          <rect x="10.6" y="7" width="16.8" height="20.6" rx="4" transform="rotate(6 19 17.3)" fill={glass} opacity="0.82" stroke={rim} strokeWidth="0.7" />
          <rect x="8.2" y="8.4" width="17.6" height="20.6" rx="4" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <rect x="11.6" y="13.2" width="10.8" height="2.2" rx="1.1" fill={deep} fillOpacity="0.46" />
          <rect x="11.6" y="17.4" width="10.8" height="2.2" rx="1.1" fill={deep} fillOpacity="0.32" />
          <rect x="11.6" y="21.6" width="7.2" height="2.2" rx="1.1" fill="#68A4DF" fillOpacity="0.72" />
        </>
      );

    case 'design':
      return (
        <>
          <path
            d="M18 7.6 C11.8 7.6 7 12.2 7 18 C7 23.8 11.8 28.4 17.8 28.4 C19.5 28.4 20.6 27.3 20.6 25.9 C20.6 25.2 20.3 24.6 20 24.1 C19.6 23.6 19.4 23.1 19.4 22.5 C19.4 21.3 20.4 20.4 21.6 20.4 H24 C27 20.4 29 18.2 29 15.6 C29 11.1 24.1 7.6 18 7.6 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            filter={sh}
          />
          <circle cx="12.6" cy="17.4" r="2.15" fill="#D47496" />
          <circle cx="15.2" cy="12.4" r="2.15" fill="#6AA8E4" />
          <circle cx="21" cy="12.2" r="2.15" fill="#E4AA5C" />
          <circle cx="24.4" cy="16" r="2.05" fill="#54BE9E" />
          <circle cx="14.6" cy="23.2" r="1.75" fill={deep} fillOpacity="0.36" />
        </>
      );

    case 'kanban':
      return (
        <>
          <rect x="6" y="7.8" width="24" height="20.4" rx="5.6" fill={glass} opacity="0.64" stroke={rim} strokeWidth="0.8" />
          <rect x="8.8" y="10.8" width="5.1" height="14.2" rx="2.1" fill={body} stroke={bevel} strokeWidth="0.8" filter={sh} />
          <rect x="15.45" y="10.8" width="5.1" height="10.2" rx="2.1" fill={body} stroke={bevel} strokeWidth="0.8" filter={sh} />
          <rect x="22.1" y="10.8" width="5.1" height="12.4" rx="2.1" fill="#CBEBFF" fillOpacity="0.9" stroke={rim} strokeWidth="0.65" />
        </>
      );

    case 'chat':
      return (
        <>
          <path
            d="M16.2 12.6 H25.6 C27.8 12.6 29.4 14.2 29.4 16.4 V21.2 C29.4 23.4 27.8 25 25.6 25 H24.2 L26 28 L21.4 25 H16.2 C14.2 25 12.6 23.4 12.6 21.2 V16.4 C12.6 14.2 14.2 12.6 16.2 12.6 Z"
            fill={glass}
            stroke={rim}
            strokeWidth="0.7"
          />
          <path
            d="M10.4 8.2 H21.6 C23.8 8.2 25.4 9.8 25.4 12 V17.4 C25.4 19.6 23.8 21.2 21.6 21.2 H14.8 L10.2 24.4 L11.4 21.2 H10.4 C8.2 21.2 6.6 19.6 6.6 17.4 V12 C6.6 9.8 8.2 8.2 10.4 8.2 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            filter={sh}
          />
          <circle cx="12.4" cy="14.7" r="1.45" fill={deep} fillOpacity="0.46" />
          <circle cx="16" cy="14.7" r="1.45" fill={deep} fillOpacity="0.34" />
          <circle cx="19.6" cy="14.7" r="1.45" fill={deep} fillOpacity="0.24" />
        </>
      );

    case 'mail':
      return (
        <>
          <rect x="6.4" y="9.4" width="23.2" height="17.2" rx="4.6" fill={glass} stroke={rim} strokeWidth="0.75" />
          <path d="M8.6 24.6 L15.4 18.6 M27.4 24.6 L20.6 18.6" stroke={deep} strokeOpacity="0.24" strokeWidth="1.5" strokeLinecap="round" />
          <path
            d="M7.2 11.4 C7.5 10.1 8.8 9.4 10.4 9.4 H25.6 C27.2 9.4 28.5 10.1 28.8 11.4 L19.4 18.8 C18.6 19.4 17.4 19.4 16.6 18.8 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            strokeLinejoin="round"
            filter={sh}
          />
        </>
      );

    case 'calendar':
      return (
        <>
          <rect x="7.4" y="9.2" width="21.2" height="19.6" rx="4.8" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          {/* Signature Apple Coral-Rose translucent header band */}
          <path d="M7.4 14 C7.4 11.3 9.5 9.2 12.2 9.2 H23.8 C26.5 9.2 28.6 11.3 28.6 14 V15.4 H7.4 Z" fill="#DB7897" fillOpacity="0.82" />
          <rect x="12.2" y="6.6" width="2.8" height="5.2" rx="1.4" fill={body} stroke={rim} strokeWidth="0.6" />
          <rect x="21" y="6.6" width="2.8" height="5.2" rx="1.4" fill={body} stroke={rim} strokeWidth="0.6" />
          <circle cx="12.8" cy="19.4" r="1.45" fill={deep} fillOpacity="0.34" />
          <circle cx="18" cy="19.4" r="1.5" fill="#D86F90" fillOpacity="0.82" />
          <circle cx="23.2" cy="19.4" r="1.45" fill={deep} fillOpacity="0.34" />
          <circle cx="12.8" cy="24" r="1.45" fill={deep} fillOpacity="0.34" />
          <circle cx="18" cy="24" r="1.45" fill={deep} fillOpacity="0.34" />
          <circle cx="23.2" cy="24" r="1.45" fill={deep} fillOpacity="0.24" />
        </>
      );

    case 'bookmark':
      return (
        <>
          <path
            d="M14 9.2 H24.2 C25.6 9.2 26.8 10.4 26.8 11.8 V28.4 L19.1 24.2 L11.4 28.4 V11.8 C11.4 10.4 12.6 9.2 14 9.2 Z"
            fill={glass}
            opacity="0.74"
            stroke={rim}
            strokeWidth="0.7"
            strokeLinejoin="round"
          />
          <path
            d="M11.6 7.4 H21.8 C23.2 7.4 24.4 8.6 24.4 10 V27 L16.7 22.6 L9 27 V10 C9 8.6 10.2 7.4 11.6 7.4 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            strokeLinejoin="round"
            filter={sh}
          />
          {/* Subtle warm champagne-gold star accent */}
          <path
            d="M16.7 11.2 L17.6 13.1 L19.7 13.4 L18.2 14.8 L18.6 16.9 L16.7 15.9 L14.8 16.9 L15.2 14.8 L13.7 13.4 L15.8 13.1 Z"
            fill="#EBB25E"
            fillOpacity="0.88"
          />
        </>
      );

    // ── Storage, Sync & Downloads (6) ──────────────────────────────────────────
    case 'folder':
      return (
        <>
          <path
            d="M6.8 12.2 C6.8 10.1 8.4 8.6 10.4 8.6 H15 C16.2 8.6 17.2 9.2 18 10.2 L19 11.4 H25.6 C27.6 11.4 29.2 13 29.2 15 V24.2 C29.2 26.2 27.6 27.8 25.6 27.8 H10.4 C8.4 27.8 6.8 26.2 6.8 24.2 Z"
            fill={glass}
            stroke={rim}
            strokeWidth="0.75"
          />
          <rect x="6.8" y="13.8" width="22.4" height="14" rx="4.2" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <rect x="13" y="17.2" width="10" height="1.9" rx="0.95" fill={deep} fillOpacity="0.24" />
        </>
      );

    case 'cloud':
      return (
        <>
          <path
            d="M13 23.6 H26.2 C28.6 23.6 30.4 21.8 30.4 19.6 C30.4 17.6 29 16 27.1 15.6 C26.6 12.4 23.8 10 20.4 10 C17.8 10 15.5 11.4 14.4 13.5 C11.6 13.8 9.6 16.1 9.6 18.8 C9.6 21.5 11.2 23.6 13 23.6 Z"
            fill={glass}
            opacity="0.78"
            stroke={rim}
            strokeWidth="0.7"
          />
          <path
            d="M11 26.4 H24.4 C27.2 26.4 29.4 24.3 29.4 21.6 C29.4 19.2 27.7 17.2 25.4 16.8 C24.9 13.2 21.8 10.6 18 10.6 C14.6 10.6 11.7 12.8 10.8 16 C8.3 16.4 6.6 18.5 6.6 21.1 C6.6 24.1 8.5 26.4 11 26.4 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            filter={sh}
          />
        </>
      );

    case 'download':
      return (
        <>
          <path
            d="M7.6 21.4 V24.4 C7.6 26.4 9.2 28 11.2 28 H24.8 C26.8 28 28.4 26.4 28.4 24.4 V21.4"
            fill="none"
            stroke={detail}
            strokeWidth="3.7"
            strokeLinecap="round"
            opacity="0.94"
          />
          <path d="M18 7.6 V21.2" stroke={body} strokeWidth="4.0" strokeLinecap="round" filter={sh} />
          <path
            d="M12.2 16 L18 22.2 L23.8 16"
            fill="none"
            stroke={body}
            strokeWidth="3.8"
            strokeLinecap="round"
            strokeLinejoin="round"
            filter={sh}
          />
        </>
      );

    case 'backup':
      return (
        <>
          <path
            d="M10.8 8.6 H25.2 C26.4 8.6 27.4 9.4 27.7 10.6 L29.2 18.6 H6.8 L8.3 10.6 C8.6 9.4 9.6 8.6 10.8 8.6 Z"
            fill={glass}
            stroke={rim}
            strokeWidth="0.75"
            strokeLinejoin="round"
          />
          <rect x="6.8" y="17.8" width="22.4" height="9.8" rx="3.8" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <circle cx="23.8" cy="22.7" r="1.75" fill="#6BB8F5" />
          <rect x="10.4" y="21.6" width="8.6" height="2.2" rx="1.1" fill={deep} fillOpacity="0.34" />
        </>
      );

    case 'share':
      return (
        <>
          <path d="M11.6 18 L24 11.4 M11.6 18 L24 24.6" stroke={detail} strokeWidth="3.1" strokeLinecap="round" opacity="0.94" />
          <circle cx="24.2" cy="11.2" r="4.3" fill={glass} stroke={rim} strokeWidth="0.75" />
          <circle cx="24.2" cy="24.8" r="4.3" fill={glass} stroke={rim} strokeWidth="0.75" />
          <circle cx="11.2" cy="18" r="4.9" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
          <circle cx="11.2" cy="18" r="1.75" fill={deep} fillOpacity="0.32" />
        </>
      );

    case 'rss':
      return (
        <>
          <path d="M9.4 8.6 A 18 18 0 0 1 27.4 26.6" fill="none" stroke={detail} strokeWidth="3.6" strokeLinecap="round" opacity="0.82" />
          <path d="M9.4 15.2 A 11.4 11.4 0 0 1 20.8 26.6" fill="none" stroke={body} strokeWidth="3.7" strokeLinecap="round" filter={sh} />
          <circle cx="11.4" cy="24.6" r="3.7" fill={body} stroke={bevel} strokeWidth="0.95" filter={sh} />
        </>
      );

    // ── Media, Homelab & Games (8) ─────────────────────────────────────────────
    case 'media':
      return (
        <>
          <circle cx="18" cy="18" r="11.2" fill={glass} opacity="0.66" stroke={rim} strokeWidth="0.8" />
          <path
            d="M14.6 12 C14.6 10.9 15.8 10.3 16.8 10.9 L24.8 16.1 C25.7 16.7 25.7 18.3 24.8 18.9 L16.8 24.1 C15.8 24.7 14.6 24.1 14.6 23 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            strokeLinejoin="round"
            filter={sh}
          />
        </>
      );

    case 'photo':
      return (
        <>
          {/* Sky-crystal frame + warm golden sun + rose-blush & snow-pearl dual peaks */}
          <rect x="6.6" y="8" width="22.8" height="20" rx="5.2" fill={glass} opacity="0.62" stroke={rim} strokeWidth="0.8" />
          <circle cx="12.8" cy="13.6" r="2.6" fill="#FFE09E" stroke={rim} strokeWidth="0.55" />
          <path d="M8.4 25.8 L15.4 17.6 L22.4 25.8 Z" fill="#F2B8CD" fillOpacity="0.82" strokeLinejoin="round" />
          <path d="M13 26.2 L21.4 15.2 L27.8 26.2 Z" fill={body} stroke={bevel} strokeWidth="0.85" strokeLinejoin="round" filter={sh} />
        </>
      );

    case 'music':
      return (
        <>
          <circle cx="18.2" cy="18.2" r="10.4" fill={glass} opacity="0.52" stroke={rim} strokeWidth="0.7" />
          <path
            d="M15.4 23.2 V11.4 L25.6 9.2 V21"
            fill="none"
            stroke={body}
            strokeWidth="3.4"
            strokeLinecap="round"
            strokeLinejoin="round"
            filter={sh}
          />
          <path d="M15.4 14.4 L25.6 12.2" stroke={detail} strokeWidth="2.4" strokeLinecap="round" opacity="0.9" />
          <ellipse cx="12.8" cy="23.8" rx="3.8" ry="3.0" transform="rotate(-14 12.8 23.8)" fill={body} stroke={bevel} strokeWidth="0.85" filter={sh} />
          <ellipse cx="23" cy="21.6" rx="3.8" ry="3.0" transform="rotate(-14 23 21.6)" fill={body} stroke={bevel} strokeWidth="0.85" filter={sh} />
        </>
      );

    case 'book':
      return (
        <>
          <path
            d="M18 10.6 C20.6 9 24.4 8.6 28.4 9.6 V25.8 C24.4 24.8 20.6 25.2 18 26.8 Z"
            fill={glass}
            stroke={rim}
            strokeWidth="0.75"
            strokeLinejoin="round"
          />
          <path
            d="M18 10.6 C15.4 9 11.6 8.6 7.6 9.6 V25.8 C11.6 24.8 15.4 25.2 18 26.8 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            strokeLinejoin="round"
            filter={sh}
          />
          <path d="M10.8 14.2 H15.2 M10.8 18 H15.2 M20.8 14.2 H25.2 M20.8 18 H24.4" stroke={deep} strokeOpacity="0.3" strokeWidth="1.7" strokeLinecap="round" />
        </>
      );

    case 'game':
      return (
        <>
          {/* Overlapping Liquid Glass Tangram shards */}
          <circle cx="12.6" cy="22.8" r="5" fill={glass} stroke={rim} strokeWidth="0.75" />
          <rect x="18.6" y="18.2" width="9.4" height="9.4" rx="2.9" fill="#BEF2E4" fillOpacity="0.86" stroke={rim} strokeWidth="0.75" />
          <path
            d="M18 7.0 L25 18.2 H11 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            strokeLinejoin="round"
            filter={sh}
          />
        </>
      );

    case 'home':
      return (
        <>
          <path
            d="M10 16.4 L18 10 L26 16.4 V25.6 C26 27 24.9 28 23.5 28 H12.5 C11.1 28 10 27 10 25.6 Z"
            fill={glass}
            stroke={rim}
            strokeWidth="0.75"
            strokeLinejoin="round"
          />
          <rect x="15.2" y="19.4" width="5.6" height="8.4" rx="2.4" fill="#F6C574" fillOpacity="0.84" stroke={rim} strokeWidth="0.6" />
          <path
            d="M6.8 16.6 L16.7 8.4 C17.5 7.7 18.5 7.7 19.3 8.4 L29.2 16.6 C29.8 17.2 29.4 18.4 28.4 18.4 H26.2 L18 11.6 L9.8 18.4 H7.6 C6.6 18.4 6.2 17.2 6.8 16.6 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            strokeLinejoin="round"
            filter={sh}
          />
        </>
      );

    case 'camera':
      return (
        <>
          <path
            d="M13 8.8 H23 L24.4 11.6 H26.6 C28.2 11.6 29.4 12.8 29.4 14.4 V24.6 C29.4 26.2 28.2 27.4 26.6 27.4 H9.4 C7.8 27.4 6.6 26.2 6.6 24.6 V14.4 C6.6 12.8 7.8 11.6 9.4 11.6 H11.6 Z"
            fill={body}
            stroke={bevel}
            strokeWidth="0.95"
            strokeLinejoin="round"
            filter={sh}
          />
          <circle cx="18" cy="19.5" r="5.7" fill={glass} stroke={deep} strokeOpacity="0.26" strokeWidth="0.8" />
          <circle cx="18" cy="19.5" r="3.45" fill={deep} fillOpacity="0.54" />
          <circle cx="16.8" cy="18.3" r="1.25" fill="#FFFFFF" fillOpacity="0.92" />
          <circle cx="25.2" cy="15.2" r="1.2" fill="#77B6EE" />
        </>
      );

    case 'globe':
    default:
      return (
        <>
          <circle cx="18" cy="18" r="10.8" fill={glass} opacity="0.72" stroke={rim} strokeWidth="0.8" />
          <ellipse cx="18" cy="18" rx="5.2" ry="10.5" fill="none" stroke={detail} strokeWidth="2.3" opacity="0.9" />
          <path d="M7.6 18 H28.4" stroke={detail} strokeWidth="2.3" strokeLinecap="round" opacity="0.88" />
          <path d="M18 7.3 A 10.7 10.7 0 0 0 8.5 22.8" fill="none" stroke={body} strokeWidth="3.1" strokeLinecap="round" filter={sh} />
          <circle cx="13.8" cy="13.2" r="2.2" fill="#FFFFFF" fillOpacity="0.62" />
        </>
      );
  }
}

export function LiquidGlyph({
  presetKey,
  tone,
  className = 'h-6 w-6'
}: {
  presetKey: string;
  tone: GlassTone;
  className?: string;
}) {
  const uid = useId().replace(/:/g, '');
  const opt = LIQUID_TONE_OPTICS[tone] || LIQUID_TONE_OPTICS.steel;

  const ctx: GlyphContext = {
    body: `url(#${uid}-body)`,
    glass: `url(#${uid}-glass)`,
    accent: `url(#${uid}-accent)`,
    bevel: `url(#${uid}-bevel)`,
    sh: `url(#${uid}-sh)`,
    rim: 'rgba(255,255,255,0.84)',
    detail: opt.detailFill,
    deep: opt.detailDeep,
    opt
  };

  return (
    <svg viewBox="0 0 36 36" className={className} fill="none" aria-hidden="true">
      <defs>
        <linearGradient id={`${uid}-body`} x1="16%" y1="0%" x2="84%" y2="100%">
          <stop offset="0%" stopColor="#FFFFFF" stopOpacity="0.99" />
          <stop offset="52%" stopColor={opt.pearlMid} stopOpacity="0.96" />
          <stop offset="100%" stopColor={opt.pearlEnd} stopOpacity="0.89" />
        </linearGradient>
        <linearGradient id={`${uid}-bevel`} x1="0%" y1="0%" x2="0%" y2="100%">
          <stop offset="0%" stopColor="#FFFFFF" stopOpacity="0.98" />
          <stop offset="48%" stopColor="#FFFFFF" stopOpacity="0.62" />
          <stop offset="100%" stopColor={opt.bevelBottom} stopOpacity="0.88" />
        </linearGradient>
        <linearGradient id={`${uid}-glass`} x1="12%" y1="0%" x2="88%" y2="100%">
          <stop offset="0%" stopColor={opt.glassTop} stopOpacity="0.82" />
          <stop offset="100%" stopColor={opt.glassBottom} stopOpacity="0.48" />
        </linearGradient>
        <linearGradient id={`${uid}-accent`} x1="0%" y1="0%" x2="100%" y2="100%">
          <stop offset="0%" stopColor={opt.glassTop} stopOpacity="0.94" />
          <stop offset="100%" stopColor={opt.detailFill} stopOpacity="0.72" />
        </linearGradient>
        {/* 2-stage Apple Liquid Glass depth: soft extruded milky bottom bevel + colored ambient refraction shadow */}
        <filter id={`${uid}-sh`} x="-24%" y="-20%" width="148%" height="156%">
          <feDropShadow dx="0" dy="0.8" stdDeviation="0.45" floodColor={opt.bevelBottom} floodOpacity="0.45" result="extrude" />
          <feDropShadow in="SourceGraphic" dx="0" dy="1.75" stdDeviation="1.35" floodColor={opt.glyphShadow} floodOpacity="0.34" result="cast" />
          <feMerge>
            <feMergeNode in="cast" />
            <feMergeNode in="extrude" />
            <feMergeNode in="SourceGraphic" />
          </feMerge>
        </filter>
      </defs>
      {renderGlyphLayers(presetKey, ctx)}
    </svg>
  );
}
