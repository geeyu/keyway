import type { CSSProperties } from 'react';
import type { LucideIcon } from 'lucide-react';
import { firstChar } from '../../lib/api';
import { resolveServiceIconSpec, type GlassTone } from '../../lib/icons';
import { LIQUID_TONE_OPTICS, LiquidGlyph, type LiquidToneOptics } from './liquidGlyphs';
import type { Service } from '../../lib/types';

interface ServiceAvatarProps {
  svc: Partial<Service>;
  size?: 'xs' | 'sm' | 'md' | 'lg';
}

const SIZE_MAP = {
  xs: { box: 'h-6 w-6 rounded-[var(--kw-radius-icon-xs)]', icon: 'h-3.5 w-3.5', glyph: 'h-[92%] w-[92%]', text: 'text-xs', stroke: 2.25 },
  sm: { box: 'h-9 w-9 rounded-[var(--kw-radius-icon-sm)]', icon: 'h-4 w-4', glyph: 'h-[92%] w-[92%]', text: 'text-sm', stroke: 2.2 },
  md: { box: 'h-10 w-10 rounded-[var(--kw-radius-icon-md)]', icon: 'h-5 w-5', glyph: 'h-[92%] w-[92%]', text: 'text-base', stroke: 2.15 },
  lg: { box: 'h-12 w-12 rounded-[var(--kw-radius-icon-lg)]', icon: 'h-6 w-6', glyph: 'h-[92%] w-[92%]', text: 'text-lg', stroke: 2.1 }
};

interface LiquidGlassRecipe {
  bg: string;
  shadow: string;
  frostedBg: string;
  frostedText: string;
  frostedBorder: string;
  glyphShadow: string;
}

/**
 * 4-Layer Apple Liquid Glass (iOS 26 / macOS Tahoe) Optical Cushion Recipe:
 * 1. Overhead curved liquid meniscus dome highlight
 * 2. Bottom-edge internal chromatic caustic bounce
 * 3. Diagonal crystal refraction sheen
 * 4. Luminous mid-light translucent mineral glass substrate + specular lensing bevel & colored cast shadow
 */
function buildLiquidRecipe(opt: LiquidToneOptics): LiquidGlassRecipe {
  return {
    bg: [
      'radial-gradient(88% 38% at 50% -2%, rgba(255,255,255,0.62) 0%, rgba(255,255,255,0.16) 54%, rgba(255,255,255,0) 100%)',
      `radial-gradient(88% 48% at 54% 106%, rgba(${opt.causticRGB},0.64) 0%, rgba(${opt.causticRGB},0.20) 56%, rgba(${opt.causticRGB},0) 86%)`,
      'linear-gradient(138deg, rgba(255,255,255,0.34) 0%, rgba(255,255,255,0.06) 38%, rgba(255,255,255,0) 46%, rgba(255,255,255,0.16) 100%)',
      `linear-gradient(164deg, ${opt.top} 0%, ${opt.mid} 52%, ${opt.bottom} 100%)`
    ].join(', '),
    shadow: [
      `0 6px 15px -4px rgba(${opt.shadowRGB},0.30)`,
      `0 1.5px 3px rgba(${opt.shadowRGB},0.14)`,
      'inset 0 1.5px 0.5px rgba(255,255,255,0.92)',
      'inset 1.25px 0 0.5px rgba(255,255,255,0.44)',
      'inset 0 -1.5px 1.5px rgba(255,255,255,0.42)',
      'inset 0 0 0 1px rgba(255,255,255,0.38)'
    ].join(', '),
    frostedBg: [
      'radial-gradient(92% 66% at 50% -8%, rgba(255,255,255,0.96) 0%, rgba(255,255,255,0) 72%)',
      `radial-gradient(86% 82% at 50% 80%, rgba(${opt.frostedRGB},0.14) 0%, rgba(255,255,255,0) 76%)`,
      `linear-gradient(180deg, rgba(255,255,255,0.94) 0%, ${opt.frostedTintEnd} 100%)`
    ].join(', '),
    frostedText: opt.frostedText,
    frostedBorder: `rgba(${opt.frostedRGB},0.18)`,
    glyphShadow: opt.glyphShadow
  };
}

export const GLASS_RECIPES: Record<GlassTone, LiquidGlassRecipe> = {
  obsidian: buildLiquidRecipe(LIQUID_TONE_OPTICS.obsidian),
  sapphire: buildLiquidRecipe(LIQUID_TONE_OPTICS.sapphire),
  steel: buildLiquidRecipe(LIQUID_TONE_OPTICS.steel),
  indigo: buildLiquidRecipe(LIQUID_TONE_OPTICS.indigo),
  violet: buildLiquidRecipe(LIQUID_TONE_OPTICS.violet),
  emerald: buildLiquidRecipe(LIQUID_TONE_OPTICS.emerald),
  teal: buildLiquidRecipe(LIQUID_TONE_OPTICS.teal),
  rose: buildLiquidRecipe(LIQUID_TONE_OPTICS.rose),
  amber: buildLiquidRecipe(LIQUID_TONE_OPTICS.amber),
  slate: buildLiquidRecipe(LIQUID_TONE_OPTICS.slate)
};

export function glassTileStyle(tone: GlassTone, variant: 'jewel' | 'frosted' = 'jewel'): CSSProperties {
  const r = GLASS_RECIPES[tone] || GLASS_RECIPES.steel;
  if (variant === 'frosted') {
    return {
      background: r.frostedBg,
      color: r.frostedText,
      border: `1px solid ${r.frostedBorder}`,
      boxShadow:
        '0 3px 8px -3px rgba(15,23,42,0.10), inset 0 1.5px 0 rgba(255,255,255,0.98), inset 0 -1px 0 rgba(15,23,42,0.05)'
    };
  }
  return {
    background: r.bg,
    boxShadow: r.shadow
  };
}

/**
 * Reusable Apple Liquid Glass Icon Tile:
 * - 'jewel' + presetKey: Luminous lighter Liquid Glass tile with hand-crafted multi-layer thick milky-glass emblem
 * - 'jewel' + LucideIcon: Luminous Liquid Glass tile with thickened frosted-duotone icon
 * - 'frosted': Clear tinted porcelain Liquid Glass tile for secondary settings/log/KPI rows
 */
export function GlassIconTile({
  presetKey,
  icon: Icon,
  label,
  tone = 'steel',
  variant = 'jewel',
  size = 'sm',
  className = ''
}: {
  presetKey?: string;
  icon?: LucideIcon;
  label?: string;
  tone?: GlassTone;
  variant?: 'jewel' | 'frosted';
  size?: 'xs' | 'sm' | 'md' | 'lg';
  className?: string;
}) {
  const sz = SIZE_MAP[size];
  const isJewel = variant === 'jewel';
  const recipe = GLASS_RECIPES[tone] || GLASS_RECIPES.steel;

  return (
    <span
      style={glassTileStyle(tone, variant)}
      className={`relative inline-flex shrink-0 items-center justify-center overflow-hidden ${
        isJewel ? 'text-white' : ''
      } ${sz.box} ${className}`}
      aria-hidden="true"
    >
      {presetKey && isJewel ? (
        <LiquidGlyph presetKey={presetKey} tone={tone} className={sz.glyph} />
      ) : Icon ? (
        <Icon
          className={sz.icon}
          strokeWidth={sz.stroke}
          fill={isJewel ? 'rgba(255,255,255,0.20)' : 'currentColor'}
          fillOpacity={isJewel ? 1 : 0.13}
          style={
            isJewel
              ? { filter: `drop-shadow(0 1.4px 1.8px ${recipe.glyphShadow}66)` }
              : undefined
          }
        />
      ) : (
        <span
          className={`font-semibold leading-none tracking-tight ${sz.text}`}
          style={
            isJewel
              ? { textShadow: `0 1.4px 2.2px ${recipe.glyphShadow}70` }
              : undefined
          }
        >
          {label}
        </span>
      )}
    </span>
  );
}

/**
 * Apple Liquid Glass Multi-Layer Service Avatar.
 */
export function ServiceAvatar({ svc, size = 'md' }: ServiceAvatarProps) {
  const iconSpec = (svc.icon || '').trim();

  if (iconSpec === 'none') {
    return (
      <GlassIconTile
        label={firstChar(svc.name)}
        tone="steel"
        variant="jewel"
        size={size}
      />
    );
  }

  const { key, Icon, tone } = resolveServiceIconSpec(svc);
  return <GlassIconTile presetKey={key} icon={Icon} tone={tone} variant="jewel" size={size} />;
}
