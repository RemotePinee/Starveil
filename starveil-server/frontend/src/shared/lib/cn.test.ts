import { describe, expect, it } from 'vitest';
import { buttonClass } from '@/shared/ui/Button';
import { cn } from './cn';

describe('cn & buttonClass', () => {
  it('preserves text-on-accent alongside custom font-size tokens', () => {
    const sm = buttonClass('primary', 'sm');
    const md = buttonClass('primary', 'md');
    expect(sm).toContain('bg-accent');
    expect(sm).toContain('text-on-accent');
    expect(sm).toContain('text-kicker');
    expect(sm).toContain('rounded-button');
    expect(md).toContain('text-on-accent');
    expect(md).toContain('text-body');
  });

  it('merges custom rounded tokens cleanly without losing text colors', () => {
    expect(cn('rounded-panel text-primary text-body', 'rounded-card')).toBe('text-primary text-body rounded-card');
    expect(cn('rounded-button', 'rounded-control')).toBe('rounded-control');
    expect(cn('text-secondary text-micro', 'text-accent')).toBe('text-micro text-accent');
  });
});
