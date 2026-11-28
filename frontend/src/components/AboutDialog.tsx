import { useEffect, useRef, useState } from 'react';
import { Modal, Descriptions, Typography, Space, Button, Alert, Progress } from 'antd';
import { RefreshCw, Download, ExternalLink } from 'lucide-react';
import { JNJ } from '../theme/jnj';
import { api, onEvent } from '../services/api';
import { errorText } from '../lib/errors';
import type { AppInfo, UpdateInfo, UpdateProgress } from '../types';

// 关于窗口里的小机关：5 秒内在项目图标上点 8 次。
// 这段逻辑有意保持安静——图标不显示手型光标、也没有任何悬停反馈。
const EGG_CLICKS = 8;
const EGG_WINDOW_MS = 5000;
const EGG_IMAGE = '/easteregg/easter_egg.png';
const EGG_AUDIO = '/easteregg/Small-dog-barking-sound-effect.mp3';
// 内容区做成 331×331 的正方形，图片 310×310 在正中（四周各留 10.5px）；
// antd 的标题栏在内容区上方，所以整个弹窗外框会比 331 更高。
const EGG_CONTENT_SIZE = 331;
const EGG_IMAGE_SIZE = 310;

export interface AboutDialogProps {
  open: boolean;
  onClose: () => void;
  initialUpdate?: UpdateInfo | null;
  onUpdateChecked?: (info: UpdateInfo) => void;
}

export function AboutDialog({ open, onClose, initialUpdate, onUpdateChecked }: AboutDialogProps) {
  const [info, setInfo] = useState<AppInfo | null>(null);
  const [updateInfo, setUpdateInfo] = useState<UpdateInfo | null>(initialUpdate ?? null);
  const [checking, setChecking] = useState(false);
  const [updating, setUpdating] = useState(false);
  const [updateErr, setUpdateErr] = useState<string | null>(null);
  const [updateProgress, setUpdateProgress] = useState<UpdateProgress | null>(null);
  const [checkedOnce, setCheckedOnce] = useState(false);
  const [eggOpen, setEggOpen] = useState(false);
  const eggClicks = useRef<number[]>([]);
  const eggAudio = useRef<HTMLAudioElement | null>(null);
  // 彩蛋是靠"点图标"触发的，紧接着我们会主动关掉关于窗口；这个标记让
  // "关于窗口关闭就收掉彩蛋"的清理逻辑跳过这一次有意为之的关闭。
  const eggTookOver = useRef(false);

  useEffect(() => {
    if (initialUpdate) {
      setUpdateInfo(initialUpdate);
    }
  }, [initialUpdate]);

  useEffect(() => {
    const off = onEvent<UpdateProgress>('update:progress', (p) => {
      if (p) setUpdateProgress(p);
    });
    return () => off();
  }, []);

  const stopEggAudio = () => {
    const audio = eggAudio.current;
    if (!audio) return;
    audio.pause();
    audio.currentTime = 0;
    eggAudio.current = null;
  };

  // 关掉关于窗口或组件卸载时都别留下声音。
  useEffect(() => {
    if (open) return;
    if (eggTookOver.current) return;
    setEggOpen(false);
    stopEggAudio();
  }, [open]);

  useEffect(() => stopEggAudio, []);

  useEffect(() => {
    if (!open) return;
    api.getAppInfo().then(setInfo).catch(() => setInfo(null));
    setUpdateErr(null);
  }, [open]);

  const handleCheckUpdate = async () => {
    setChecking(true);
    setUpdateErr(null);
    try {
      const res = await api.checkUpdate();
      setUpdateInfo(res);
      setCheckedOnce(true);
      onUpdateChecked?.(res);
    } catch (e) {
      setUpdateErr(errorText(e));
    } finally {
      setChecking(false);
    }
  };

  const handleApplyUpdate = async () => {
    setUpdating(true);
    setUpdateErr(null);
    setUpdateProgress({ stage: '正在准备下载更新…', percent: 0, downloaded: 0, total: updateInfo?.assetSize ?? 0 });
    try {
      await api.applyUpdate();
    } catch (e) {
      setUpdateErr(errorText(e));
      setUpdating(false);
    }
  };

  const openReleaseInBrowser = () => {
    const url = updateInfo?.releaseUrl || 'https://github.com/jiegun314/project_clear/releases/latest';
    if (window.runtime?.BrowserOpenURL) {
      window.runtime.BrowserOpenURL(url);
    } else {
      window.open(url, '_blank', 'noopener,noreferrer');
    }
  };

  const closeEgg = () => {
    eggTookOver.current = false;
    setEggOpen(false);
    stopEggAudio();
  };

  const onLogoClick = () => {
    const now = Date.now();
    const recent = eggClicks.current.filter((t) => now - t < EGG_WINDOW_MS);
    recent.push(now);
    eggClicks.current = recent;
    if (recent.length < EGG_CLICKS) return;

    eggClicks.current = [];
    stopEggAudio();
    // 声音必须在点击回调里就起播：WKWebView 只认用户手势，而弹窗要等下一帧才挂载。
    const audio = new Audio(EGG_AUDIO);
    audio.loop = true;
    audio.volume = 0.75;
    void audio.play().catch(() => undefined);
    eggAudio.current = audio;
    // 彩蛋接管屏幕：关于窗口同时关掉。
    eggTookOver.current = true;
    setEggOpen(true);
    onClose();
  };

  return (
    <>
      <Modal open={open} onCancel={onClose} onOk={onClose} okText="关闭" cancelButtonProps={{ style: { display: 'none' } }} width={520} footer={null}>
        <div style={{ textAlign: 'center', padding: '8px 0 4px' }}>
          <img
            src="/clear.png"
            alt="CLEAR"
            draggable={false}
            onClick={onLogoClick}
            onError={(e) => {
              (e.currentTarget as HTMLImageElement).style.display = 'none';
            }}
            // 光标保持默认箭头：不要给出"这里可以点"的暗示。
            style={{ width: 84, height: 84, objectFit: 'contain', cursor: 'default' }}
          />
          <div style={{ fontSize: 26, fontWeight: 700, color: JNJ.red, letterSpacing: 4, marginTop: 6 }}>
            CLEAR
          </div>
          <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginTop: 2 }}>
            {info?.fullName ?? 'Consolidation & Loading of Enterprise Analytics for Replenishment'}
          </Typography.Text>
          <div style={{ marginTop: 6, color: JNJ.text, fontSize: 13 }}>MPS 数据整合与补货分析平台</div>
          <div style={{ marginTop: 4, display: 'inline-flex', alignItems: 'center', gap: 8 }}>
            <span style={{ color: JNJ.textMuted, fontSize: 12 }}>版本 {info?.version ?? '—'}</span>
            <Button
              size="small"
              icon={<RefreshCw size={12} />}
              loading={checking}
              disabled={updating}
              onClick={() => void handleCheckUpdate()}
              style={{ fontSize: 12, height: 24 }}
            >
              检查更新
            </Button>
          </div>
        </div>

        {updateErr && (
          <Alert
            type="warning"
            showIcon
            style={{ marginTop: 12 }}
            message="自动更新未能完成"
            description={
              <Space direction="vertical" size={4} style={{ width: '100%' }}>
                <span style={{ fontSize: 12 }}>{updateErr}</span>
                <Button size="small" type="link" icon={<ExternalLink size={12} />} onClick={openReleaseInBrowser} style={{ padding: 0 }}>
                  前往 GitHub Release 页面手动下载
                </Button>
              </Space>
            }
          />
        )}

        {!updateErr && checkedOnce && updateInfo && !updateInfo.hasUpdate && (
          <Alert
            type="success"
            showIcon
            style={{ marginTop: 12 }}
            message={`当前已是最新版本（v${updateInfo.currentVersion}）`}
          />
        )}

        {updateInfo?.hasUpdate && (
          <div
            style={{
              marginTop: 12,
              padding: '10px 12px',
              background: JNJ.surfaceAlt,
              border: `1px solid ${JNJ.red}`,
              borderRadius: 6,
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
              <span style={{ fontWeight: 600, color: JNJ.red, fontSize: 13 }}>
                发现新版本 v{updateInfo.latestVersion}
              </span>
              <Space size={6}>
                <Button
                  size="small"
                  type="text"
                  icon={<ExternalLink size={12} />}
                  onClick={openReleaseInBrowser}
                  style={{ fontSize: 12 }}
                >
                  Release 页面
                </Button>
                <Button
                  size="small"
                  type="primary"
                  icon={<Download size={13} />}
                  loading={updating}
                  disabled={!updateInfo.assetUrl}
                  onClick={() => void handleApplyUpdate()}
                  style={{ background: JNJ.red, borderColor: JNJ.red, fontSize: 12 }}
                >
                  {updating ? '正在更新…' : '立即更新并重启'}
                </Button>
              </Space>
            </div>
            {updateInfo.notes && (
              <div
                style={{
                  marginTop: 8,
                  maxHeight: 120,
                  overflowY: 'auto',
                  whiteSpace: 'pre-wrap',
                  fontSize: 12,
                  color: JNJ.text,
                  background: JNJ.surface,
                  padding: '6px 8px',
                  borderRadius: 4,
                  border: `1px solid ${JNJ.border}`,
                }}
              >
                {updateInfo.notes}
              </div>
            )}
            {updating && updateProgress && (
              <div style={{ marginTop: 8 }}>
                <div style={{ fontSize: 11, color: JNJ.textMuted, marginBottom: 2 }}>
                  {updateProgress.stage}
                </div>
                <Progress percent={updateProgress.percent} size="small" status="active" strokeColor={JNJ.red} />
              </div>
            )}
            <div style={{ marginTop: 6, fontSize: 11, color: JNJ.textMuted }}>
              更新过程仅替换程序本体，本地参数设定（config）与历史数据库（data）将 100% 完整保留。
            </div>
          </div>
        )}

        <Descriptions
          column={1}
          size="small"
          bordered
          style={{ marginTop: 16 }}
          labelStyle={{ width: 92, color: JNJ.text, fontSize: 12 }}
          contentStyle={{ fontSize: 12 }}
          items={[
            { key: 'd', label: '数据目录', children: info?.dataDir ?? '—' },
            { key: 'c', label: '参数文件', children: info?.configPath ?? '—' },
            { key: 'db', label: '数据库', children: info?.database ?? '—' },
            { key: 'g', label: '运行环境', children: `${info?.goVersion ?? ''} · ${info?.platform ?? ''}` },
          ]}
        />
        <Space direction="vertical" size={2} style={{ marginTop: 12, width: '100%' }}>
          <Typography.Text type="secondary" style={{ fontSize: 11 }}>
            技术方案：Go + Wails + Excelize，前端 React + Ant Design。
          </Typography.Text>
          <Typography.Text type="secondary" style={{ fontSize: 11 }}>
            每周整合一次，永久数据按周码命名（如 2639），重复整合将覆盖原表。
          </Typography.Text>
        </Space>
      </Modal>

      <Modal
        open={eggOpen}
        onCancel={closeEgg}
        footer={null}
        centered
        // 点遮罩不关闭：触发它的那一下点击就落在刚出现的遮罩上，默认行为会把它自己关掉；
        // 关这个弹窗只认右上角的按钮。
        mask={{ closable: false }}
        width={EGG_CONTENT_SIZE}
        title="🐶Puppy Approved!🐾"
        // 面板内边距在 style.css 里按这个类名归零，内容区才能是整 331×331。
        rootClassName="egg-modal"
        styles={{
          // 标题栏用淡灰底，和白色主体区分开。
          header: { padding: '12px 16px', marginBottom: 0, background: JNJ.fill },
          body: {
            height: EGG_CONTENT_SIZE,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            // 内边距交给 flex 居中处理，内容区才能保持 331×331。
            padding: 0,
          },
        }}
      >
        <img
          src={EGG_IMAGE}
          alt=""
          draggable={false}
          style={{
            width: EGG_IMAGE_SIZE,
            height: EGG_IMAGE_SIZE,
            objectFit: 'contain',
            display: 'block',
          }}
        />
      </Modal>
    </>
  );
}
