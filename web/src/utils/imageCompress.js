// 礼品封面在手机端上传前压缩：手机原图常见 3–15MB、4000px 以上，
// 先缩到最长边 2048 再上传，减少移动网络等待；GIF 保持原图交给后端校验。
const MAX_UPLOAD_BYTES = 20 * 1024 * 1024;
const COMPRESS_MAX_EDGE = 2048;
const COMPRESS_QUALITY = 0.85;
const COMPRESS_MIN_BYTES = 1.5 * 1024 * 1024;

function loadImage(file) {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file);
    const img = new Image();
    img.decoding = 'async';
    img.onload = () => resolve({ img, url });
    img.onerror = () => { URL.revokeObjectURL(url); reject(new Error('无法读取这张图片')); };
    img.src = url;
  });
}

function canvasToBlob(canvas, type, quality) {
  return new Promise((resolve) => {
    canvas.toBlob((blob) => resolve(blob), type, quality);
  });
}

function renameForType(name, type) {
  const base = String(name || 'image').replace(/\.[^.]+$/, '') || 'image';
  if (type === 'image/png') return base + '.png';
  return base + '.jpg';
}

// 返回适合上传的 File：小图原样返回，大图/大尺寸照片压缩后再上传。
export async function prepareGiftImage(file) {
  if (!file) throw new Error('请选择图片');
  if (file.type && !file.type.startsWith('image/')) throw new Error('请选择图片文件');
  if (file.type === 'image/gif') {
    if (file.size > MAX_UPLOAD_BYTES) throw new Error('GIF 图片超过 20MB，请先压缩后再上传');
    return file;
  }

  let loaded;
  try {
    loaded = await loadImage(file);
  } catch (e) {
    if (file.size > MAX_UPLOAD_BYTES) {
      throw new Error('图片超过 20MB 且当前浏览器无法压缩（如 HEIC 格式），请先转成 JPG 后再上传');
    }
    return file;
  }

  const { img, url } = loaded;
  try {
    const width = img.naturalWidth || img.width;
    const height = img.naturalHeight || img.height;
    if (!width || !height) {
      if (file.size > MAX_UPLOAD_BYTES) throw new Error('图片无法解析，请换一张 JPG/PNG 图片后再上传');
      return file;
    }
    const maxEdge = Math.max(width, height);
    const needResize = maxEdge > COMPRESS_MAX_EDGE;
    const needCompress = needResize || file.size > COMPRESS_MIN_BYTES || file.size > MAX_UPLOAD_BYTES;
    if (!needCompress && file.size <= MAX_UPLOAD_BYTES) return file;

    const scale = Math.min(1, COMPRESS_MAX_EDGE / maxEdge);
    const targetW = Math.max(1, Math.round(width * scale));
    const targetH = Math.max(1, Math.round(height * scale));
    const canvas = document.createElement('canvas');
    canvas.width = targetW;
    canvas.height = targetH;
    const ctx = canvas.getContext('2d');
    if (!ctx) {
      if (file.size > MAX_UPLOAD_BYTES) throw new Error('当前浏览器不支持图片压缩，请先压缩到 20MB 内再上传');
      return file;
    }
    const outputType = file.type === 'image/png' ? 'image/png' : 'image/jpeg';
    if (outputType === 'image/jpeg') {
      ctx.fillStyle = '#fff';
      ctx.fillRect(0, 0, targetW, targetH);
    }
    ctx.drawImage(img, 0, 0, targetW, targetH);

    const blob = await canvasToBlob(canvas, outputType, COMPRESS_QUALITY);
    if (!blob || blob.size === 0) {
      if (file.size > MAX_UPLOAD_BYTES) throw new Error('图片压缩失败，请先压缩到 20MB 内再上传');
      return file;
    }
    const useCompressed = blob.size < file.size;
    if (!useCompressed && file.size <= MAX_UPLOAD_BYTES) return file;
    if (blob.size > MAX_UPLOAD_BYTES) {
      throw new Error('图片压缩后仍超过 20MB，请裁剪或换一张分辨率更低的图片');
    }
    return new File([blob], renameForType(file.name, outputType), { type: outputType, lastModified: Date.now() });
  } finally {
    URL.revokeObjectURL(url);
  }
}
