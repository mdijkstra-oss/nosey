/// <reference types="vite/client" />

// For tools that read .ts files without the Vue language plugin (typescript-eslint). vue-tsc resolves the real file.
declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent
  export default component
}
