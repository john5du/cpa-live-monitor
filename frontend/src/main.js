import './styles/base.css';
import './styles/layout.css';
import './styles/log.css';
import './styles/detail.css';
import './styles/settings.css';
import './styles/motion.css';
import './styles/responsive.css';
import {mount} from 'svelte';
import App from './App.svelte';
import {startLanguage} from './lib/i18n.svelte.js';
import {startTheme} from './lib/theme.svelte.js';
import {restoreKey} from './lib/app.svelte.js';

startLanguage();
startTheme();
mount(App, {target: document.body});
restoreKey();
