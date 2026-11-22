import { useCallback, useEffect, useRef, useState } from 'react';
import QRCode from 'qrcode';
import { ArrowsClockwise } from '@phosphor-icons/react';
import { buttonClass } from '@/shared/ui/Button';
import { useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { api, ApiError } from '@/shared/api/client';
import { sessionKeys } from '@/shared/api/auth';
import type { UserInfo } from '@/shared/api/types';

type Ticket = { ticket: string; secret: string; qr_text: string; expires_in: number };
type Poll = { status: 'pending' | 'confirmed' | 'expired'; user?: UserInfo };

/**
 * 扫码登录：Web 出二维码 → App「我的」右上角扫码确认 → 本页轮询拿到会话。
 *
 * 轮询带 secret（创建时只回给这个浏览器），别人拿到 ticket 也换不走会话；
 * 确认后票据一次性作废，刷新页面就要重新扫。
 */
export function QrLoginPanel({ redirect }: { redirect?: string }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [ticket, setTicket] = useState<Ticket | null>(null);
  const [image, setImage] = useState('');
  const [state, setState] = useState<'loading' | 'pending' | 'expired' | 'error'>('loading');
  const [message, setMessage] = useState('');
  const [left, setLeft] = useState(0);
  const ticketRef = useRef<Ticket | null>(null);

  const create = useCallback(async () => {
    setState('loading');
    setMessage('');
    setImage('');
    try {
      const next = await api.get<Ticket>('v1.auth/qrCreate');
      ticketRef.current = next;
      setTicket(next);
      setLeft(next.expires_in);
      setImage(await QRCode.toDataURL(next.qr_text, { width: 240, margin: 1 }));
      setState('pending');
    } catch (error) {
      setState('error');
      setMessage(error instanceof ApiError ? error.message : '二维码生成失败，请刷新重试');
    }
  }, []);

  useEffect(() => {
    void create();
  }, [create]);

  // 轮询：pending 每 2 秒问一次；过期就停，等用户点刷新。
  useEffect(() => {
    if (!ticket || state !== 'pending') return;
    let stopped = false;
    const timer = window.setInterval(async () => {
      try {
        const result = await api.get<Poll>('v1.auth/qrPoll', { ticket: ticket.ticket, secret: ticket.secret });
        if (stopped) return;
        if (result.status === 'expired') {
          setState('expired');
          setMessage('二维码已过期，请刷新');
          return;
        }
        if (result.status === 'confirmed' && result.user) {
          stopped = true;
          window.clearInterval(timer);
          queryClient.setQueryData(sessionKeys.me(), result.user);
          void navigate({ href: redirect || '/' });
        }
      } catch (error) {
        if (stopped) return;
        setState('error');
        setMessage(error instanceof ApiError ? error.message : '扫码状态查询失败');
      }
    }, 2000);
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, [ticket, state, redirect, queryClient, navigate]);

  useEffect(() => {
    if (state !== 'pending' || left <= 0) return;
    const timer = window.setTimeout(() => {
      setLeft((value) => {
        if (value <= 1) setState('expired');
        return Math.max(0, value - 1);
      });
    }, 1000);
    return () => window.clearTimeout(timer);
  }, [state, left]);

  return (
    <div className="qr-login">
      <div className="qr-frame">
        {image ? (
          <img src={image} alt="扫码登录二维码" className="qr-image" />
        ) : (
          <div className="qr-placeholder">
            <span>{state === 'error' ? '生成失败' : '生成中…'}</span>
          </div>
        )}
        {state === 'pending' ? <span aria-hidden className="qr-scan" /> : null}
      </div>

      <p className="qr-status" aria-live="polite">
        {state === 'pending'
          ? `打开 Starveil App →「我的」右上角扫码，${left} 秒内有效`
          : message || '正在生成二维码…'}
      </p>

      {state === 'expired' || state === 'error' ? (
        <div className="qr-actions">
          <button type="button" onClick={() => void create()} className={buttonClass('secondary', 'sm')}>
            <ArrowsClockwise className="size-3.5" aria-hidden />
            刷新二维码
          </button>
        </div>
      ) : null}

      <p className="qr-hint">扫码后请在 App 里确认；网页不会显示或保存你的密码。</p>
    </div>
  );
}
