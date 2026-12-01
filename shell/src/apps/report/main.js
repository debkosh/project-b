import { createApp } from 'vue';
import '@/design.css';
import ReportApp from './ReportApp.vue';
import { phone } from '@/phone.js';
import { connect, inputs, mark } from './state.js';

mark('report.script');
inputs();
document.documentElement.classList.toggle('touch', phone);
createApp(ReportApp).mount('#app');
connect();
