export const toastState = $state({message: ''});

let timer;

export function showToast(message) {
  toastState.message = message;
  clearTimeout(timer);
  timer = setTimeout(() => {
    toastState.message = '';
  }, 1800);
}
