// material-ui
import { Alert, FormControlLabel, IconButton, Snackbar, Stack, Switch, Tooltip, Typography, useTheme } from '@mui/material';
import { ArrowDownOutlined, CopyOutlined, FieldTimeOutlined, QuestionCircleOutlined } from '@ant-design/icons';
import * as React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

// HJSON is a superset of JSON, so import is always relaxed and only the
// display side needs a switch. The JSON view shows compose comments as the
// cosmos.compose.<path> labels they are stored in, so switching loses nothing.
// Format is a display preference, remembered per browser.
//
// Both two-way choices (Hjson/JSON, Runtime/Set) are small MUI switches with a
// label — the control the runtime view already used — and copy/export are bare
// icon buttons with a tooltip, as in the servapp action bar. They all sit in
// one row next to the Edit button.

export const HJSON_DOCS_URL = 'https://hjson.github.io/';

const STORAGE_KEY = 'cosmos-hjson-json-display';

export const getJsonDisplayDefault = () => {
  try {
    return localStorage.getItem(STORAGE_KEY) === 'true';
  } catch (e) {
    return false;
  }
};

export const setJsonDisplayDefault = (json) => {
  try {
    localStorage.setItem(STORAGE_KEY, json ? 'true' : 'false');
  } catch (e) {
  }
};

export const useJsonDisplayPreference = () => {
  const [json, setJson] = useState(getJsonDisplayDefault);
  const update = (next) => {
    setJson(next);
    setJsonDisplayDefault(next);
  };
  return [json, update];
};

// The Hjson file-type glyph — the official icon from
// https://icon-icons.com/icon/file-type-light-hjson/130461 (the Seti theme's
// `file_type_light_hjson.svg`), path data used verbatim. Inlined rather than
// imported as an asset: the icon-icons CDN answers 403 to non-browser clients,
// and the file's second shape is unpainted (black), which disappears on the
// dark editor background — currentColor lets that part follow the theme while
// the mark keeps its own green.
export const HjsonIcon = ({ style, size = 16 }) => (
  <svg viewBox="0 0 32 32" role="img" aria-hidden="true" focusable="false"
    style={{ width: size, height: size, fill: 'currentColor', display: 'block', ...style }}>
    <path d="M17.632 21.158c.335-1.724 1.652-2.3 3.107-2.633 1.356-.315 2.735-.53 4.105-.785a6 6 0 0 0 1.658-.534 2.18 2.18 0 0 0 1.266-2.573c-.087-.461-.03-.654.5-.75 1.664-.3 1.7-.29 1.73 1.4a3.52 3.52 0 0 1-2.074 3.359 16.4 16.4 0 0 1-4.608 1.226c-.745.149-1.5.263-2.233.451-1.667.427-2.22 1.257-1.959 2.943.062.4-.022.581-.431.58a1 1 0 0 0-.15.022c-1.289.265-1.289.265-1.7-.917a1.79 1.79 0 0 0-1.993-1.408 42 42 0 0 0-5.321.856 18 18 0 0 1-3.62.4A3.8 3.8 0 0 1 2 19.035c-.013-.206 0-.34.235-.382.5-.087 1-.188 1.493-.283.273-.052.348.1.379.339.281 2.185 2 2.448 3.717 2.163 2.024-.338 4.038-.733 6.061-1.078a3.53 3.53 0 0 1 3.747 1.364" style={{ fill: '#01ca24' }} />
    <path d="M14.206 10.749C12.675 10.138 11.247 9.573 9.824 9c-.246-.1-.457-.271-.385-.578.082-.347.349-.384.657-.345q1.662.206 3.325.4c.243.029.419.085.459.39.078.594.203 1.185.326 1.882m2.5 2.541c-.063-.361-.317-.267-.525-.19s-.57-.066-.488.382c.281 1.545.564 3.09.828 4.638.071.414.319.269.557.246.273-.027.53-.046.44-.388-.276-1.592-.544-3.14-.818-4.688Zm.933-5.3a1.155 1.155 0 0 0-1.2 1.193 1.26 1.26 0 0 0 1.177 1.4 1.11 1.11 0 0 0 1.147-1.146 1.281 1.281 0 0 0-1.125-1.447Z" />
  </svg>
);

// A switch and its label, in the style the runtime view used: primary-tinted
// knob/track, label in the theme text colour.
const SwitchWithLabel = ({ checked, onChange, icon, label, tooltip, ariaLabel }) => {
  const theme = useTheme();
  const control = (
    <Switch
      size="small"
      checked={checked}
      onChange={(e) => onChange(e.target.checked)}
      inputProps={{ 'aria-label': ariaLabel || label }}
      sx={{
        '& .MuiSwitch-switchBase.Mui-checked': {
          color: theme.palette.primary.main,
          '&:hover': { backgroundColor: theme.palette.primary.main + '22' },
        },
        '& .MuiSwitch-switchBase.Mui-checked + .MuiSwitch-track': {
          backgroundColor: theme.palette.primary.main,
          opacity: 1,
        },
        '& .MuiSwitch-track': {
          backgroundColor: theme.palette.mode === 'dark' ? theme.palette.grey[600] : theme.palette.grey[400],
          opacity: 1,
        },
      }}
    />
  );
  return (
    <Tooltip title={tooltip} placement="top">
      <FormControlLabel
        control={control}
        label={
          <Stack direction="row" spacing={0.5} alignItems="center" component="span">
            {icon}
            <Typography variant="body2" sx={{ color: theme.palette.text.primary }}>
              {label}
            </Typography>
          </Stack>
        }
        sx={{ '& .MuiFormControlLabel-label': { color: theme.palette.text.primary }, mr: 0 }}
      />
    </Tooltip>
  );
};

// The Hjson switch: on = Hjson (comments, unquoted keys), off = strict JSON.
// The switch is labelled with the format it turns ON, and the caption under the
// row spells out the combination that is showing.
export const HjsonFormatToggle = ({ value, onChange, tooltip }) => {
  const { t } = useTranslation();
  return (
    <SwitchWithLabel
      checked={!value}
      onChange={(next) => onChange(!next)}
      icon={<HjsonIcon />}
      label={t('components.hjsonFormat.hjson')}
      tooltip={tooltip || t('components.hjsonFormat.hjsonSwitchTooltip')}
      ariaLabel={t('components.hjsonFormat.hjsonSwitchAria')}
    />
  );
};

// Which config is displayed: the values the user set (container minus image
// defaults) or everything Docker resolved at runtime.
export const HjsonSourceToggle = ({ runtime, onChange, tooltip }) => {
  const { t } = useTranslation();
  return (
    <SwitchWithLabel
      checked={runtime}
      onChange={onChange}
      icon={<FieldTimeOutlined style={{ fontSize: 16 }} />}
      label={t('components.hjsonFormat.sourceRuntime')}
      tooltip={tooltip || t('components.hjsonFormat.sourceRuntimeSwitchTooltip')}
      ariaLabel={t('components.hjsonFormat.sourceRuntime')}
    />
  );
};

export const HjsonHelpIcon = ({ tooltip, docsUrl = HJSON_DOCS_URL, style, label }) => {
  const { t } = useTranslation();
  return (
    <Tooltip
      title={tooltip || (
        <span style={{ whiteSpace: 'pre-line' }}>
          {t('components.hjsonFormat.help')}{'\n'}
          {t('components.hjsonFormat.moreInfos')}{' '}
          <a href={docsUrl} target="_blank" rel="noopener noreferrer" style={{ textDecoration: 'underline' }}>
            {t('components.hjsonFormat.docsLink')}
          </a>
        </span>
      )}
    >
      {/* Tooltip needs a DOM element it can attach a tabindex to, so the icon is
          wrapped in a plain span (a custom component would swallow the props). */}
      <span style={{ display: 'inline-flex', alignItems: 'center' }} aria-label={label || t('components.hjsonFormat.helpAria')}>
        <QuestionCircleOutlined style={{ fontSize: 14, cursor: 'help', opacity: 0.6, ...style }} />
      </span>
    </Tooltip>
  );
};

// The caption naming the view on screen. Editing a container has four views
// (set/runtime x Hjson/JSON); the compose import has no runtime side, and
// payload views (API previews, events) have neither labels nor a runtime
// state, so each gets wording that matches what it can show.
// variant: 'compose' (editing a container) | 'import' | 'payload'.
export const HjsonFormatHint = ({ json, variant = 'payload', runtime, sx }) => {
  const { t } = useTranslation();
  const key = variant === 'compose'
    ? (runtime
      ? (json ? 'components.hjsonFormat.descRuntimeJson' : 'components.hjsonFormat.descRuntimeHjson')
      : (json ? 'components.hjsonFormat.descSetJson' : 'components.hjsonFormat.descSetHjson'))
    : variant === 'import'
      ? (json ? 'components.hjsonFormat.descImportJson' : 'components.hjsonFormat.descImportHjson')
      : (json ? 'components.hjsonFormat.jsonHint' : 'components.hjsonFormat.hjsonHint');
  return (
    <Typography variant="caption" color="text.secondary" sx={{ display: 'block', ...sx }}>
      {t(key)}
    </Typography>
  );
};

// Copy what is displayed, in the format that is displayed.
export const HjsonCopyButton = ({ getText, label, tooltip, style, size }) => {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    let text;
    try {
      text = typeof getText === 'function' ? getText() : getText;
    } catch (e) {
      console.error(e);
      return;
    }
    if (text === undefined || text === null) return;
    text = String(text);

    let ok = true;
    try {
      await navigator.clipboard.writeText(text);
    } catch (e) {
      // The Clipboard API needs a secure context; execCommand covers plain HTTP.
      try {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        document.body.removeChild(ta);
      } catch (e2) {
        ok = false;
        console.error(e2);
      }
    }
    if (ok) setCopied(true);
  };

  return <>
    <Tooltip title={tooltip || t('components.hjsonFormat.copyTooltip')} placement="top">
      <IconButton onClick={copy} size={size} style={style} aria-label={label || t('components.hjsonFormat.copy')}>
        <CopyOutlined />
      </IconButton>
    </Tooltip>
    <Snackbar
      open={copied}
      autoHideDuration={2500}
      onClose={() => setCopied(false)}
      anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
    >
      <Alert severity="success" variant="filled" onClose={() => setCopied(false)}>
        {t('components.hjsonFormat.copied')}
      </Alert>
    </Snackbar>
  </>;
};

// Downloads strict JSON only: a file you keep should be the format every JSON
// parser takes, so it converts from any view — Hjson text in, comments folded
// into cosmos.compose.<path> labels, compliant .json out.
export const HjsonExportButton = ({ getText, filename = 'compose.json', tooltip, style, size }) => {
  const { t } = useTranslation();

  const exportFile = async () => {
    let content;
    try {
      content = typeof getText === 'function' ? getText() : getText;
      if (typeof content !== 'string') content = JSON.stringify(content, null, 2);
    } catch (e) {
      console.error(e);
      return;
    }
    if (content === undefined || content === null) return;

    const blob = new Blob([String(content)], { type: 'application/json;charset=utf-8' });
    const link = document.createElement('a');
    link.href = URL.createObjectURL(blob);
    link.download = filename;
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    // Firefox needs the object URL to outlive the click.
    setTimeout(() => URL.revokeObjectURL(link.href), 1000);
  };

  return (
    <Tooltip title={tooltip || t('components.hjsonFormat.exportTooltip')} placement="top">
      <IconButton onClick={exportFile} size={size} style={style} aria-label={t('components.hjsonFormat.export')}>
        <ArrowDownOutlined />
      </IconButton>
    </Tooltip>
  );
};

// The one row of view actions used by every payload view: help, the two
// switches, copy, export.
export const HjsonViewToolbar = ({
  json, onJsonChange,
  runtime, onRuntimeChange,
  getText, exportText, filename,
  showHelp = true,
  sx,
}) => (
  <Stack direction="row" spacing={1} alignItems="center" sx={sx}>
    {showHelp && <HjsonHelpIcon />}
    <HjsonFormatToggle value={json} onChange={onJsonChange} />
    {onRuntimeChange && <HjsonSourceToggle runtime={runtime} onChange={onRuntimeChange} />}
    {getText && <HjsonCopyButton getText={getText} />}
    {exportText && <HjsonExportButton getText={exportText} filename={filename} />}
  </Stack>
);

