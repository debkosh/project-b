import { createApp } from 'vue';
import '@/design.css';
import TasksApp from './TasksApp.vue';
import { connect, inputs, mark } from './state.js';

mark('tasks.script');
inputs();
createApp(TasksApp).mount('#app');
connect();
