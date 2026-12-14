import { GrainGradient } from '@paper-design/shaders-react';

/**
 * 独立异步入口包装：静态具名导入 `GrainGradient` 让 Rollup 精准 tree-shake
 * 其余未使用的着色器，同时保持按需懒加载。
 */
export default GrainGradient;
