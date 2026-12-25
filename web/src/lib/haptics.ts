import { WebHaptics } from 'web-haptics';

export type HapticStyle = 'selection' | 'light' | 'medium' | 'success' | 'error';

let instance: WebHaptics | null = null;

function getHaptics(): WebHaptics | null {
  if (typeof window === 'undefined') return null;
  if (!instance) {
    try {
      instance = new WebHaptics();
    } catch {
      return null;
    }
  }
  return instance;
}

/**
 * Triggers native-grade haptic feedback via `web-haptics`
 * (uses Safari `<input type="checkbox" switch>` Taptic Engine on iOS 18+,
 * and falls back to Vibration API on Android; silent no-op on desktop).
 */
export function triggerHaptic(style: HapticStyle = 'selection'): void {
  const h = getHaptics();
  if (!h) return;
  try {
    switch (style) {
      case 'selection':
        void h.trigger([{ duration: 12, intensity: 0.35 }]);
        break;
      case 'light':
        void h.trigger([{ duration: 18, intensity: 0.45 }]);
        break;
      case 'medium':
        void h.trigger('nudge');
        break;
      case 'success':
        void h.trigger('success');
        break;
      case 'error':
        void h.trigger('error');
        break;
    }
  } catch {
    // Ignore unsupported environments
  }
}
