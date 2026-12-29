export const toastState = $state({message: '', model: ''});

let timer;

export function showToast(message, model = '') {
  toastState.model = model;
  toastState.message = message;
  clearTimeout(timer);
  timer = setTimeout(() => {
    toastState.message = '';
    toastState.model = '';
  }, 1800);
}
